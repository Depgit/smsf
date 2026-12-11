package genHandler

import (
	"net/http"
)

func PostTimerExpiryNotificationAPI(w http.ResponseWriter, r *http.Request) {

	w.WriteHeader(http.StatusNoContent)
}

func PostUeauthenticationConfChangeNotification(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
