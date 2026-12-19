package deezer

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestChercher(t *testing.T) {
	var appels atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if appels.Add(1) == 1 { // quota depasse au premier appel (statut 200)
			w.Write([]byte(`{"error":{"type":"Exception","message":"Quota limit exceeded","code":4}}`))
			return
		}
		if q := r.URL.Query().Get("q"); q != `artist:"a" track:"b"` {
			t.Errorf("q = %q", q)
		}
		w.Write([]byte(`{"data":[{"id":3,"title":"Song (Live)","title_short":"Song","title_version":"(Live)",
		 "duration":200,"rank":5,"artist":{"name":"Art"},"album":{"title":"Alb","cover_big":"http://x/big.jpg"}}]}`))
	}))
	defer srv.Close()
	sauve, sauveEsp := BaseURL, Espacement
	BaseURL, Espacement = srv.URL, time.Millisecond
	defer func() { BaseURL, Espacement = sauve, sauveEsp }()

	ms, err := Chercher(`artist:"a" track:"b"`, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || ms[0].TitreCourt != "Song" || ms[0].Version != "(Live)" || ms[0].Artiste != "Art" ||
		ms[0].Album != "Alb" || ms[0].Pochette != "http://x/big.jpg" || ms[0].Duree != 200 {
		t.Errorf("morceaux : %+v", ms)
	}
}

func TestChercherErreur(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"error":{"message":"bad","code":800}}`))
	}))
	defer srv.Close()
	sauve := BaseURL
	BaseURL = srv.URL
	defer func() { BaseURL = sauve }()
	if _, err := Chercher("x", 5); err == nil {
		t.Fatal("erreur attendue")
	}
}
