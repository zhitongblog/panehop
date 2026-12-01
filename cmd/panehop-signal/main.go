package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/signaling"
)

func main() {
	var (
		addr     = flag.String("addr", ":8080", "HTTP listen address")
		webDir   = flag.String("web", "frontend/dist", "Optional static Web UI directory")
		turnURL  = flag.String("turn-url", os.Getenv("TURN_URL"), "Optional custom TURN URL")
		turnUser = flag.String("turn-user", os.Getenv("TURN_USER"), "Optional custom TURN username")
		turnPass = flag.String("turn-pass", os.Getenv("TURN_PASS"), "Optional custom TURN password")
		cfKeyID   = flag.String("cf-turn-key", os.Getenv("CF_TURN_KEY_ID"), "Cloudflare Realtime TURN Key ID")
		cfToken   = flag.String("cf-turn-token", os.Getenv("CF_TURN_API_TOKEN"), "Cloudflare Realtime TURN API Token")
		accessKey = flag.String("access-key", os.Getenv("ACCESS_KEY"), "Optional access key to restrict signaling & TURN usage")
	)
	flag.Parse()

	srv := signaling.NewServer(ice.Options{
		CustomTURNURL:  *turnURL,
		CustomTURNUser: *turnUser,
		CustomTURNPass: *turnPass,
		CFTurnKeyID:    *cfKeyID,
		CFTurnAPIToken: *cfToken,
		AccessKey:      *accessKey,
	})

	var staticHandler http.Handler
	if info, err := os.Stat(*webDir); err == nil && info.IsDir() {
		staticHandler = http.FileServer(http.Dir(*webDir))
	}

	log.Printf("[panehop-signal] listening on %s", *addr)
	if err := http.ListenAndServe(*addr, srv.Handler(staticHandler)); err != nil {
		log.Fatal(err)
	}
}
