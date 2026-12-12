package app

import (
	"errors"
	"os"
	"strings"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/store"
	"github.com/louis49/merlinus/internal/youtube"
)

// YouTubeDisponible indique si yt-dlp et ffmpeg sont installes (l'IHM affiche
// sinon la marche a suivre au lieu du champ de recherche).
func (a *App) YouTubeDisponible() bool { return youtube.Disponible() }

// ChercherYouTube renvoie les videos correspondant a la requete.
func (a *App) ChercherYouTube(requete string) ([]youtube.Resultat, error) {
	res, err := youtube.Rechercher(a.ctx, requete, 20)
	if err != nil {
		return nil, erreurYouTube(err)
	}
	return res, nil
}

// ImporterYouTube telecharge l'audio d'une video et l'ajoute aux histoires
// perso, comme un fichier local : meme remux m4a -> aac, meme registre, meme
// dedup par contenu. Le titre de la video remplace les tags du fichier, et sa
// vignette sert d'illustration (best-effort).
func (a *App) ImporterYouTube(id, titre string) (HistoirePerso, error) {
	if !youtube.IDValide(id) {
		return HistoirePerso{}, errIHM("err_youtube_id")
	}
	dossier, err := os.MkdirTemp("", "merlinus-yt-")
	if err != nil {
		return HistoirePerso{}, errDetail("err_youtube_telechargement", err)
	}
	defer os.RemoveAll(dossier)

	chemin, err := youtube.Telecharger(a.ctx, id, dossier)
	if err != nil {
		return HistoirePerso{}, erreurYouTube(err)
	}
	h, err := a.importerChemin(chemin)
	if err != nil {
		return HistoirePerso{}, errDetail("err_youtube_telechargement", err)
	}

	// Titre complet : la serialisation pour la boite le nettoie et le borne
	// (playlist.nettoyerTitreBoite / tronquerTitre).
	if t := strings.Join(strings.Fields(titre), " "); t != "" {
		a.RenommerHistoirePerso(h.UUID, t)
		h.Titre = t
	}
	if !h.Cover {
		if jpg, e := library.ImageJPEG128(youtube.VignetteURL(id)); e == nil {
			if store.Save(library.CheminIllustration(h.UUID), jpg) == nil {
				a.marquerCoverPerso(h.UUID)
				h.Cover = true
				h.Img = imgDataURL(h.UUID)
			}
		}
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
