//go:build !windows

package youtube

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fauxOutil ecrit un script shell executable et le designe via la variable
// d'environnement env. Les arguments recus sont consignes dans <dir>/args.
func fauxOutil(t *testing.T, env, corps string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "outil")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + filepath.Join(dir, "args") + "\"\n" + corps
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(env, p)
	return dir
}

func lireArgs(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

const jsonRecherche = `{"_type":"playlist","entries":[
 {"id":"dQw4w9WgXcQ","title":" Comptine ","channel":"Chaine A","duration":212.0},
 {"id":"aaaaaaaaaaa","title":"Direct","uploader":"B","live_status":"is_live"},
 {"id":"pas-un-id","title":"Invalide"},
 {"id":"bbbbbbbbbbb","title":"Sans chaine","uploader":"Uploader B"}
]}`

func TestAnalyserRecherche(t *testing.T) {
	res, err := analyserRecherche([]byte(jsonRecherche))
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("attendu 2 resultats (direct et id invalide ecartes), obtenu %d : %+v", len(res), res)
	}
	if res[0].Titre != "Comptine" || res[0].Chaine != "Chaine A" || res[0].Duree != 212 {
		t.Errorf("resultat 0 inattendu : %+v", res[0])
	}
	if res[0].Vignette != "https://i.ytimg.com/vi/dQw4w9WgXcQ/mqdefault.jpg" {
		t.Errorf("vignette : %s", res[0].Vignette)
	}
	if res[1].Chaine != "Uploader B" {
		t.Errorf("repli sur uploader attendu : %+v", res[1])
	}
}

func TestIDValide(t *testing.T) {
	for id, ok := range map[string]bool{
		"dQw4w9WgXcQ": true, "a_b-c_d-e_f": true,
		"": false, "--exec=rm -": false, "dQw4w9WgXc": false, "dQw4w9WgXcQQ": false,
	} {
		if IDValide(id) != ok {
			t.Errorf("IDValide(%q) = %v", id, !ok)
		}
	}
}

func TestRechercherPasseLaRequeteApresDoubleTiret(t *testing.T) {
	dir := fauxOutil(t, "MERLINUS_YTDLP", "cat <<'FIN'\n"+jsonRecherche+"\nFIN\n")
	res, err := Rechercher(context.Background(), "-histoires de pirates", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("attendu 2 resultats, obtenu %d", len(res))
	}
	args := lireArgs(t, dir)
	if n := len(args); n < 2 || args[n-2] != "--" || args[n-1] != "ytsearch5:-histoires de pirates" {
		t.Errorf("arguments : %q", args)
	}
}

func TestRechercheVide(t *testing.T) {
	res, err := Rechercher(context.Background(), "   ", 5)
	if err != nil || len(res) != 0 {
		t.Fatalf("requete vide : %v %v", res, err)
	}
}

func TestErreurYtDlpRemontee(t *testing.T) {
	fauxOutil(t, "MERLINUS_YTDLP", "echo 'WARNING: bof' >&2\necho 'ERROR: Video unavailable' >&2\nexit 1\n")
	_, err := Rechercher(context.Background(), "x", 5)
	if err == nil || !strings.Contains(err.Error(), "Video unavailable") {
		t.Fatalf("erreur attendue avec le message yt-dlp, obtenu %v", err)
	}
}

func TestTelecharger(t *testing.T) {
	fauxOutil(t, "MERLINUS_FFMPEG", "exit 0\n")
	// Faux yt-dlp : ecrit <dossier>/<id>.m4a a partir des options -P / -o.
	dir := fauxOutil(t, "MERLINUS_YTDLP", `
P=""; while [ $# -gt 0 ]; do [ "$1" = "-P" ] && P="$2"; shift; done
printf 'audio' > "$P/dQw4w9WgXcQ.m4a"
`)
	dest := t.TempDir()
	p, err := Telecharger(context.Background(), "dQw4w9WgXcQ", dest)
	if err != nil {
		t.Fatal(err)
	}
	if p != filepath.Join(dest, "dQw4w9WgXcQ.m4a") {
		t.Errorf("chemin : %s", p)
	}
	args := strings.Join(lireArgs(t, dir), " ")
	for _, attendu := range []string{"-x", "--audio-format m4a", "--no-playlist", "-- https://www.youtube.com/watch?v=dQw4w9WgXcQ"} {
		if !strings.Contains(args, attendu) {
			t.Errorf("argument %q absent : %s", attendu, args)
		}
	}
}

func TestTelechargerRefuseIDInvalide(t *testing.T) {
	if _, err := Telecharger(context.Background(), "--exec=x", t.TempDir()); err == nil {
		t.Fatal("un identifiant invalide doit etre refuse")
	}
}

func TestOutilIntrouvable(t *testing.T) {
	t.Setenv("MERLINUS_YTDLP", "")
	t.Setenv("PATH", "")
	sauve := dossiersOutils
	dossiersOutils = nil
	defer func() { dossiersOutils = sauve }()
	if _, err := YtDlp(); err == nil {
		t.Fatal("yt-dlp ne devrait pas etre trouve")
	}
}
