package app

import (
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/store"
	"github.com/louis49/merlinus/internal/youtube"
)

// YouTubeDisponible indique si yt-dlp et ffmpeg sont installes (l'IHM affiche
// sinon la marche a suivre au lieu du champ de recherche).
func (a *App) YouTubeDisponible() bool { return youtube.Disponible() }

// ChercherYouTube cherche les videos d'un morceau : artiste et morceau sont
// saisis separement (l'un peut etre vide) et concatenes pour YouTube ; ils
// servent ensuite a retrouver le morceau sur Deezer (ApercuYouTube).
func (a *App) ChercherYouTube(artiste, morceau string) ([]youtube.Resultat, error) {
	res, err := youtube.Rechercher(a.ctx, strings.Join(strings.Fields(artiste+" "+morceau), " "), 20)
	if err != nil {
		return nil, erreurYouTube(err)
	}
	return res, nil
}

// apercus : dernier apercu calcule par video, reutilise a l'import pour que
// l'histoire ait exactement le titre et l'illustration affiches.
var apercus = struct {
	sync.Mutex
	m map[string]youtube.Apercu
}{m: map[string]youtube.Apercu{}}

// ApercuYouTube calcule le titre et l'illustration qu'aurait la video une fois
// importee : variante Deezer (si le morceau y est reconnu) et variante YouTube
// (titre nettoye, vignette recadree). Ne renvoie pas d'erreur : au pire, la
// variante YouTube sans image.
func (a *App) ApercuYouTube(r youtube.Resultat, artiste, morceau string) youtube.Apercu {
	if !youtube.IDValide(r.ID) {
		return youtube.Apercu{ID: r.ID}
	}
	ap := youtube.Apercevoir(r, artiste, morceau)
	apercus.Lock()
	if len(apercus.m) > 300 {
		apercus.m = map[string]youtube.Apercu{}
	}
	apercus.m[r.ID] = ap
	apercus.Unlock()
	return ap
}

// ImporterYouTube telecharge l'audio d'une video et l'ajoute aux histoires
// perso, comme un fichier local : meme remux m4a -> aac, meme registre, meme
// dedup par contenu. Titre et illustration viennent de l'apercu affiche :
// variante Deezer si avecDeezer (et disponible), sinon variante YouTube.
func (a *App) ImporterYouTube(r youtube.Resultat, artiste, morceau string, avecDeezer bool) (HistoirePerso, error) {
	if !youtube.IDValide(r.ID) {
		return HistoirePerso{}, errIHM("err_youtube_id")
	}
	apercus.Lock()
	ap, ok := apercus.m[r.ID]
	apercus.Unlock()
	if !ok {
		ap = youtube.Apercevoir(r, artiste, morceau)
	}
	v := ap.YouTube
	if avecDeezer && ap.Deezer != nil {
		v = *ap.Deezer
	}

	dossier, err := os.MkdirTemp("", "merlinus-yt-")
	if err != nil {
		return HistoirePerso{}, errDetail("err_youtube_telechargement", err)
	}
	defer os.RemoveAll(dossier)

	chemin, err := youtube.Telecharger(a.ctx, r.ID, dossier)
	if err != nil {
		return HistoirePerso{}, erreurYouTube(err)
	}
	h, err := a.importerChemin(chemin)
	if err != nil {
		return HistoirePerso{}, errDetail("err_youtube_telechargement", err)
	}

	// Titre complet : la serialisation pour la boite le nettoie et le borne
	// (playlist.TitreBoite, deja montre dans l'apercu).
	if t := strings.Join(strings.Fields(v.Titre), " "); t != "" {
		a.RenommerHistoirePerso(h.UUID, t)
		h.Titre = t
	}
	// L'illustration de l'apercu remplace toujours la precedente (reimport
	// avec l'autre variante).
	if jpg := v.JPEG(); len(jpg) > 0 && store.Save(library.CheminIllustration(h.UUID), jpg) == nil {
		a.marquerCoverPerso(h.UUID)
		h.Cover = true
		h.Img = imgDataURL(h.UUID)
	}
	return h, nil
}

// marquerCoverPerso note dans le registre qu'une illustration est presente.
func (a *App) marquerCoverPerso(uuid string) {
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	l := a.lirePerso()
	for i := range l {
		if l[i].UUID == uuid {
			l[i].Cover = true
			a.ecrirePerso(l)
			return
		}
	}
}

func erreurYouTube(err error) error {
	if errors.Is(err, youtube.ErrIntrouvable) {
		return errIHM("err_youtube_outils")
	}
	return errDetail("err_youtube_telechargement", err)
}
