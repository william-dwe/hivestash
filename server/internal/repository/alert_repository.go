package repository

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// AlertRepository tells the owner that something failed.
type AlertRepository interface {
	Alert(msg string)
}

type alertRepositoryImpl struct{ url string }

// NewAlertRepository logs alerts, and also posts them to url if it is not empty.
func NewAlertRepository(url string) AlertRepository { return alertRepositoryImpl{url} }

func (r alertRepositoryImpl) Alert(msg string) {
	log.Print("ALERT: ", msg)
	if r.url == "" {
		return
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Post(r.url, "text/plain", strings.NewReader("Hivestash: "+msg))
	if err != nil {
		log.Print("the alert could not be sent")
		return
	}
	res.Body.Close()
}
