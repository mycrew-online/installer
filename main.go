// Command mycrew-installer installs the SimConnect SDK's tools for anyone, and
// MyCrew for those signed in with a MyCrew account.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mycrew-online/installer/internal/auth"
	"github.com/mycrew-online/installer/internal/catalog"
	"github.com/mycrew-online/installer/internal/install"
	"github.com/mycrew-online/installer/internal/release"
	"github.com/mycrew-online/installer/internal/server"
	"github.com/mycrew-online/installer/internal/setup"
	"github.com/mycrew-online/installer/internal/sim"
)

// Set by the release build (-ldflags -X). Without an issuer and a client id
// the installer is guest only.
var (
	version  = "dev"
	issuer   = ""
	clientID = ""
	scopes   = ""
	apiBase  = ""
	// productName is where it installs itself; tests use another.
	productName = "MyCrew Installer"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "loopback address to serve the window at")
	dir := flag.String("dir", "", "folder to install into (default: MyCrew\\installer\\apps in the user's local application data)")
	quiet := flag.Bool("no-browser", false, "do not open the browser; print the address")
	uninstall := flag.Bool("uninstall", false, "take the installer itself off this computer")
	flag.Parse()
	if *uninstall {
		if err := remove(); err != nil {
			fail(err)
		}
		return
	}
	if err := run(*addr, *dir, *quiet); err != nil {
		fail(err)
	}
}

// remove is what Windows' list of installed apps starts.
func remove() error {
	st, err := setup.New(productName, version)
	if err != nil {
		return err
	}
	if base, err := os.UserCacheDir(); err == nil {
		// Its file cannot be deleted while it runs.
		one := &instance{dir: filepath.Join(base, "MyCrew", "installer", "apps"), version: version}
		if one.hold() == sharingViolation {
			return errors.New("The MyCrew installer is open. Close it, then remove it.")
		}
		defer one.release()
	}
	if !confirm("Remove the MyCrew installer from this computer?\n\nThe tools and liveries you installed with it stay. To remove those too, choose No and remove them in the installer first.") {
		return nil
	}
	return st.Remove()
}

func run(addr, dir string, quiet bool) error {
	if dir == "" {
		base, err := os.UserCacheDir() // %LOCALAPPDATA%
		if err != nil {
			return err
		}
		dir = filepath.Join(base, "MyCrew", "installer", "apps")
	}
	items, err := catalog.Load()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	if !ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
		return fmt.Errorf("%s is not a loopback address", addr)
	}

	u := "http://" + ln.Addr().String() + "/"
	one := &instance{dir: dir, url: u, version: version}
	if other, err := one.only(); err != nil {
		return err
	} else if other != "" { // open already: show that one
		ln.Close()
		if quiet {
			fmt.Println(other)
			return nil
		}
		return openWindow(other)
	}
	defer one.release()

	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	acc := auth.Config{Issuer: issuer, ClientID: clientID, Scopes: strings.Fields(scopes)}
	if apiBase == "" {
		acc = auth.Config{} // nothing to ask with the sign-in
	}
	store := install.New(dir)
	store.Community, store.SimRunning = sim.Community, sim.Running
	store.Clean()
	var self server.Setup
	if st, err := setup.New(productName, version); err == nil {
		st.Started()
		self = &running{st, one}
	}
	s := server.New(server.Config{
		Setup:   self,
		Detect:  sim.Detect,
		Version: version,
		Host:    ln.Addr().String(),
		Items:   items,
		Store:   store,
		Finder:  release.New(apiBase),
		Sets:    &install.Sets{Store: store, URL: install.SetsURL},
		Auth:    acc,
		OpenURL: openURL, // the sign-in belongs in the player's own browser
		Launch:  launch,
		Quit:    quit,
	})
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		// The page says when it is closed. If it could not, the installer ends
		// once nothing has asked for a while.
		for last := time.Now(); ctx.Err() == nil; last = time.Now() {
			if s.Closed() || s.Idle() > 10*time.Minute {
				quit()
			}
			time.Sleep(time.Second)
			if time.Since(last) > 10*time.Second {
				s.Touch() // the computer slept, and so did the page
			}
		}
	}()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()

	if quiet {
		fmt.Println(u)
	} else if err := openWindow(u); err != nil {
		return fmt.Errorf("could not open the browser: %w", err)
	}
	if err := srv.Serve(ln); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// running is the installer that is running, which makes way for the new one.
type running struct {
	*setup.Setup
	one *instance
}

func (r *running) Restart() error {
	r.one.release()
	err := r.Setup.Restart()
	if err != nil {
		r.one.hold()
	}
	return err
}

func fail(err error) {
	log.Print(err)
	showError(err.Error())
	os.Exit(1)
}
