package youtube

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/louis49/merlinus/internal/deezer"
	"golang.org/x/text/unicode/norm"
)

// Nettoyage des titres de clips : "Artiste - Titre (Official Video) ft. X",
// "[CLIP OFFICIEL]", "(Paroles/Lyrics)", emojis... On retire le bruit sans
// chercher a deviner l'ordre artiste / titre : la correspondance Deezer ne
// depend pas de cet ordre (voir MeilleurMorceau).

var (
	// Segment entre (), [], 【】 ou *...*.
	reSegment = regexp.MustCompile(`\([^()]*\)|\[[^\[\]]*\]|【[^【】]*】|\*[^*]*\*`)
	// Mots sans valeur dans un segment : un segment qui n'a que ceux-la (plus
	// ponctuation et annees) est retire.
	reMotsBruit = regexp.MustCompile(`(?i)\b(official|officiel|officielle|oficial|offizielles?|music|musical|video|vid[eé]o|clip|audio|lyrics?|paroles|lyric video|visuali[sz]er|hd|hq|4k|1080p|720p|mv|m/v|remaster|remastered|explicit|color coded|full|with|version|original|new|nouveau|exclusive|exclusivit[eé]|en|avec)\b`)
	// Bruit en fin de titre, hors segment ("... Original Video Full HD") :
	// expressions de plusieurs mots, ou mot isole apres un separateur (pour ne
	// pas amputer "Dalida - Paroles, paroles").
	reFinBruit    = regexp.MustCompile(`(?i)([\s|\-–—:]*\b(official\s+(music\s+)?video|official\s+audio|official\s+lyric\s+video|clip\s+officiel|audio\s+officiel|original\s+video|full\s+hd)|\s*[|\-–—:]\s*(lyrics?|paroles|hd|4k|1080p))\s*$`)
	reSeparateur  = regexp.MustCompile(`\s+[–—~]\s+|\s+-\s+`)
	reFeatRequete = regexp.MustCompile(`(?i)\s+\(?\b(feat|ft|featuring)\b\.?\s+[^\-()\[\]|]*\)?`)
	reArobase     = regexp.MustCompile(`(^|\s)@(\S)`)
	reEspaces     = regexp.MustCompile(`\s+`)
	// Chaine : "Stromae - Topic", "AdeleVEVO", "Edith Piaf Officiel".
	reChaineBruit = regexp.MustCompile(`(?i)(\s*-\s*topic$|vevo$|\s+(official|officiel|officielle|tv)$)`)
)

// sansSymboles retire emojis et pictogrammes (categorie So, selecteurs de
// variante, liants ZWJ, modificateurs de teinte).
func sansSymboles(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.So, r), unicode.Is(unicode.Cs, r),
			r >= 0xFE00 && r <= 0xFE0F, r == 0x200D, r >= 0x1F3FB && r <= 0x1F3FF:
			return -1
		}
		return r
	}, s)
}

func espaces(s string) string { return strings.TrimSpace(reEspaces.ReplaceAllString(s, " ")) }

// segmentBruit : le contenu d'un segment n'est que du bruit (ou des chiffres).
func segmentBruit(seg string) bool {
	reste := reMotsBruit.ReplaceAllString(strings.Trim(seg, "()[]【】*"), " ")
	return strings.IndexFunc(reste, func(r rune) bool { return unicode.IsLetter(r) }) < 0
}

// NettoyerTitre rend un titre de clip presentable : sans emojis, sans
// mentions "Official Video" / "Lyrics", separateurs uniformises en " - ".
// L'ordre des parties est conserve ; "ft. X" aussi.
func NettoyerTitre(titre string) string {
	t := sansSymboles(norm.NFC.String(titre))
	t = reArobase.ReplaceAllString(t, "$1$2")
	for {
		u := reSegment.ReplaceAllStringFunc(t, func(seg string) string {
			if segmentBruit(seg) {
				return " "
			}
			return seg
		})
		u = reFinBruit.ReplaceAllString(u, "")
		if u == t {
			break
		}
		t = u
	}
	// "A | B | C" : on garde les deux premieres parties utiles.
	var parties []string
	for _, p := range strings.Split(t, "|") {
		if p = espaces(p); p != "" && len(parties) < 2 {
			parties = append(parties, p)
		}
	}
	t = strings.Join(parties, " - ")
	t = reSeparateur.ReplaceAllString(t, " - ")
	t = strings.Trim(espaces(t), " -–—:|/")
	if t == "" {
		return espaces(titre)
	}
	return t
}

// NettoyerChaine retire "- Topic", "VEVO", "Officiel"... d'un nom de chaine.
func NettoyerChaine(chaine string) string {
	return espaces(reChaineBruit.ReplaceAllString(sansSymboles(chaine), ""))
}

// RequeteDeezer construit la recherche Deezer d'un clip : titre nettoye sans
// les invites ("ft. X"), complete par la chaine si le titre ne nomme pas
// d'artiste (pas de " - ").
func RequeteDeezer(titre, chaine string) string {
	q := reFeatRequete.ReplaceAllString(NettoyerTitre(titre), " ")
	q = strings.ReplaceAll(q, " - ", " ")
	q = espaces(reSegment.ReplaceAllString(q, " "))
	if !strings.Contains(NettoyerTitre(titre), " - ") {
		if c := NettoyerChaine(chaine); c != "" && !contient(normaliser(q), normaliser(c)) {
			q += " " + c
		}
	}
	return q
}

// normaliser : minuscules, sans accents, ponctuation remplacee par des espaces.
func normaliser(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '\'' || r == '’':
		default:
			b.WriteByte(' ')
		}
	}
	return espaces(b.String())
}

// contient : aiguille presente dans meule comme suite de mots entiers.
func contient(meule, aiguille string) bool {
	return aiguille != "" && strings.Contains(" "+meule+" ", " "+aiguille+" ")
}

var reFeatFin = regexp.MustCompile(`(?i)\s*[(\[]?\b(feat|ft|featuring)\b\.?\s.*$`)

// titreBase : titre Deezer sans invites ni mentions entre parentheses.
func titreBase(t string) string {
	t = reFeatFin.ReplaceAllString(t, "")
	return normaliser(reSegment.ReplaceAllString(t, " "))
}

var (
	motsVersion   = []string{"live", "remix", "mix", "acoustic", "acoustique", "unplugged", "instrumental", "karaoke", "edit", "extended", "demo", "cover", "orchestral", "piano", "slowed", "reverb", "sped", "nightcore", "remaster", "remastered"}
	motsInterdits = []string{"karaoke", "instrumental", "tribute", "originally performed", "made famous", "in the style of", "cover", "nightcore"}
	motsCompil    = []string{"hits", "best of", "compilation", "playlist", "top 50", "top 100", "now that s", "the collection"}
)

// MeilleurMorceau choisit, parmi des resultats Deezer, celui qui correspond
// au clip. Un morceau n'est retenu que si son titre ET son artiste figurent
// dans le titre de la video (ou la chaine, pour l'artiste) : peu importe
// l'ordre ou le bruit autour. Parmi eux, on prefere la meme version (live,
// remix...), une duree proche et un album qui n'est pas une compilation.
// indiceArtiste (l'artiste saisi par l'utilisateur, peut etre vide) compte
// comme si la video le nommait : une video de paroles postee par un tiers
// reste reconnue. Le titre, lui, doit toujours figurer dans la video.
// Renvoie nil sans correspondance sure.
func MeilleurMorceau(ms []deezer.Morceau, r Resultat, indiceArtiste string) *deezer.Morceau {
	titreYT := normaliser(sansSymboles(r.Titre))
	texteYT := titreYT + " " + normaliser(r.Chaine) + " " + normaliser(indiceArtiste)
	var meilleur *deezer.Morceau
	meilleurScore := 0.0
	for i := range ms {
		m := &ms[i]
		artiste := normaliser(m.Artiste)
		base := titreBase(m.TitreCourt)
		if artiste == "" || base == "" || !contient(texteYT, artiste) {
			continue
		}
		// Le titre doit apparaitre en dehors du nom d'artiste (un morceau
		// eponyme ne doit pas correspondre au seul nom de l'artiste).
		horsArtiste := espaces(strings.Replace(" "+titreYT+" ", " "+artiste+" ", " ", 1))
		if !contient(horsArtiste, base) {
			continue
		}
		// Compilation ou medley ("Best of ... | Yellow, My Universe...") : la
		// video est bien plus longue que le morceau.
		if r.Duree > 0 && m.Duree > 0 && r.Duree > 2*m.Duree+60 {
			continue
		}
		complet := normaliser(m.Titre + " " + m.Version + " " + m.Album + " " + m.Artiste)
		rejete := false
		for _, mot := range motsInterdits {
			if contient(complet, mot) && !contient(titreYT, mot) {
				rejete = true
				break
			}
		}
		if rejete {
			continue
		}
		score := 1000 + float64(len(base))/2
		versionDz := normaliser(m.Titre + " " + m.Version)
		for _, mot := range motsVersion {
			dz, yt := contient(versionDz, mot), contient(titreYT, mot)
			switch {
			case dz && yt:
				score += 20
			case dz:
				score -= 60
			}
		}
		if r.Duree > 0 && m.Duree > 0 {
			d := r.Duree - m.Duree
			if d < 0 {
				d = -d
			}
			score -= float64(min(d, 120))
		}
		album := normaliser(m.Album)
		for _, mot := range motsCompil {
			if contient(album, mot) {
				score -= 15
				break
			}
		}
		score += float64(m.Rang) / 1e7
		if meilleur == nil || score > meilleurScore {
			meilleur, meilleurScore = m, score
		}
	}
	return meilleur
}
