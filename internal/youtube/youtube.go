// Package youtube : recherche de videos YouTube et extraction de leur piste
// audio, en pilotant les binaires yt-dlp et ffmpeg installes sur la machine
// (Homebrew sur macOS). Aucun des deux n'est embarque : s'ils manquent, les
// fonctions renvoient ErrIntrouvable.
//
// L'audio est produit en .m4a AAC-LC : la bibliotheque le remuxe ensuite en
// .aac (ADTS) sans re-encodage, comme pour un import local. ffmpeg est requis
// car le m4a "DASH" servi par YouTube est fragmente (moof/trun), que le remuxer
// de la bibliotheque ne lit pas : yt-dlp le recadre en m4a classique via ffmpeg.
package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// ErrIntrouvable : yt-dlp ou ffmpeg absent de la machine.
var ErrIntrouvable = errors.New("outil introuvable")

// Resultat : une video trouvee par la recherche.
type Resultat struct {
	ID       string `json:"id"`
	Titre    string `json:"titre"`
	Chaine   string `json:"chaine"`
	Duree    int    `json:"duree"`    // secondes, 0 si inconnue (direct...)
	Vignette string `json:"vignette"` // URL d'une vignette 16:9 sans bandes
}

// Delais : recherche courte, telechargement long (episodes d'une heure).
var (
	DelaiRecherche      = 45 * time.Second
	DelaiTelechargement = 15 * time.Minute
)

// dossiersOutils : une app lancee depuis le Finder n'herite pas du PATH du
// terminal. On cherche donc d'abord dans les emplacements Homebrew usuels.
var dossiersOutils = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}

// trouver localise un binaire : variable d'environnement explicite (ex.
// MERLINUS_YTDLP), dossiers Homebrew, puis PATH.
func trouver(nom, env string) (string, error) {
	if p := strings.TrimSpace(os.Getenv(env)); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	exe := nom
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	for _, d := range dossiersOutils {
		p := filepath.Join(d, exe)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	if p, err := exec.LookPath(nom); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("%w : %s", ErrIntrouvable, nom)
}

// YtDlp et Ffmpeg renvoient le chemin des binaires (variables d'environnement
// MERLINUS_YTDLP / MERLINUS_FFMPEG pour forcer un emplacement).
func YtDlp() (string, error)  { return trouver("yt-dlp", "MERLINUS_YTDLP") }
func Ffmpeg() (string, error) { return trouver("ffmpeg", "MERLINUS_FFMPEG") }

// Disponible indique si les deux outils sont presents.
func Disponible() bool {
	_, e1 := YtDlp()
	_, e2 := Ffmpeg()
	return e1 == nil && e2 == nil
}

var reID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// IDValide : un identifiant de video YouTube (11 caracteres). Refuse tout le
// reste, en particulier ce qui ressemblerait a une option de ligne de commande.
func IDValide(id string) bool { return reID.MatchString(id) }

// executer lance yt-dlp et renvoie sa sortie standard ; en cas d'echec, la
// derniere ligne d'erreur de yt-dlp sert de message.
func executer(ctx context.Context, args ...string) ([]byte, error) {
	bin, err := YtDlp()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "PATH="+strings.Join(append(dossiersOutils, os.Getenv("PATH")), string(os.PathListSeparator)))
	masquerConsole(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("yt-dlp : delai depasse")
		}
		return nil, fmt.Errorf("yt-dlp : %s", derniereLigne(errb.String(), err))
	}
	return out.Bytes(), nil
}

func derniereLigne(s string, repli error) string {
	lignes := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lignes) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lignes[i]); l != "" {
			return strings.TrimPrefix(l, "ERROR: ")
		}
	}
	return repli.Error()
}

// Rechercher interroge YouTube (sans telecharger) et renvoie au plus n videos.
func Rechercher(ctx context.Context, requete string, n int) ([]Resultat, error) {
	requete = strings.TrimSpace(requete)
	if requete == "" {
		return []Resultat{}, nil
	}
	if n <= 0 || n > 50 {
		n = 20
	}
	ctx, cancel := context.WithTimeout(ctx, DelaiRecherche)
	defer cancel()
	// "ytsearchN:" est un pseudo-URL yt-dlp ; "--" empeche qu'une requete
	// commencant par "-" soit lue comme une option.
	out, err := executer(ctx, "--flat-playlist", "--dump-single-json", "--no-warnings",
		"--ignore-config", "--", fmt.Sprintf("ytsearch%d:%s", n, requete))
	if err != nil {
		return nil, err
	}
	return analyserRecherche(out)
}

func analyserRecherche(data []byte) ([]Resultat, error) {
	var brut struct {
		Entries []struct {
			ID         string  `json:"id"`
			Title      string  `json:"title"`
			Channel    string  `json:"channel"`
			Uploader   string  `json:"uploader"`
			Duration   float64 `json:"duration"`
			LiveStatus string  `json:"live_status"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(data, &brut); err != nil {
		return nil, fmt.Errorf("reponse yt-dlp illisible : %w", err)
	}
	res := []Resultat{}
	for _, e := range brut.Entries {
		if !IDValide(e.ID) || e.LiveStatus == "is_live" || e.LiveStatus == "is_upcoming" {
			continue // directs et premieres : rien a telecharger
		}
		ch := e.Channel
		if ch == "" {
			ch = e.Uploader
		}
		res = append(res, Resultat{
			ID: e.ID, Titre: strings.TrimSpace(e.Title), Chaine: ch,
			Duree: int(e.Duration), Vignette: VignetteURL(e.ID),
		})
	}
	return res, nil
}

// VignetteURL : vignette 320x180 (16:9, sans bandes noires, contrairement a
// hqdefault qui est en 4:3).
func VignetteURL(id string) string { return baseVignettes + id + "/mqdefault.jpg" }

// baseVignettes : racine des vignettes YouTube (remplacee dans les tests).
var baseVignettes = "https://i.ytimg.com/vi/"

// Telecharger extrait l'audio d'une video dans dossier et renvoie le chemin
// du .m4a produit (AAC-LC). Le dossier doit exister ; l'appelant le supprime.
func Telecharger(ctx context.Context, id, dossier string) (string, error) {
	if !IDValide(id) {
		return "", fmt.Errorf("identifiant YouTube invalide")
	}
	ff, err := Ffmpeg()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, DelaiTelechargement)
	defer cancel()
	// Format 140 = AAC-LC 128 kb/s en m4a : extrait sans re-encodage. A
	// defaut, n'importe quelle piste audio, convertie en AAC (LC) par ffmpeg.
	// On evite le HE-AAC (format 139), que la bibliotheque ne sait pas remuxer.
	_, err = executer(ctx,
		"--ignore-config", "--no-playlist", "--no-warnings", "--no-progress",
		"--ffmpeg-location", ff,
		"-f", "140/bestaudio[acodec^=mp4a.40.2]/bestaudio[acodec!^=mp4a]/bestaudio",
		"-x", "--audio-format", "m4a",
		"-P", dossier, "-o", "%(id)s.%(ext)s",
		"--", "https://www.youtube.com/watch?v="+id)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dossier, id+".m4a")
	if st, err := os.Stat(p); err != nil || st.Size() == 0 {
		return "", fmt.Errorf("yt-dlp n'a produit aucun fichier audio")
	}
	return p, nil
}
