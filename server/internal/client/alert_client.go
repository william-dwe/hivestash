package client

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// AlertClient tells the owner that something failed.
type AlertClient interface {
	Alert(msg string)
}

type alertClientImpl struct{ url string }

// NewAlertClient logs alerts, and also posts them to url if it is not empty.
func NewAlertClient(url string) AlertClient { return alertClientImpl{url} }

func (r alertClientImpl) Alert(msg string) {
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
