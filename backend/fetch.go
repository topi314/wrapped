package backend

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// notPublic are address ranges that aren't on the public internet, besides those netip already knows. Downloads for
// AIs must never reach the server's own network.
var notPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fc00::/7"),
}

func isPublic(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, prefix := range notPublic {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

var errNotPublic = errors.New("this address isn't on the public internet")

// newFetchClient returns the client that downloads files for AIs. It checks every address it connects to after the name
// was resolved, so neither names that point inward nor redirects reach the server's own network.
func newFetchClient(allowPrivate bool, roots *tls.Config) *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			addrPort, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if !allowPrivate && !isPublic(addrPort.Addr()) {
				return errNotPublic
			}
			return nil
		},
	}
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		TLSClientConfig:        roots,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  20 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		MaxIdleConns:           10,
		IdleConnTimeout:        30 * time.Second,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   90 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return checkFetchURL(req.URL)
		},
	}
}

func checkFetchURL(u *url.URL) error {
	if u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return errors.New("only https addresses work")
	}
	if port := u.Port(); port != "" && port != "443" {
		return errors.New("only addresses on the normal https port work")
	}
	return nil
}

// fetchAsset downloads a picture or song from the web into a project and returns its id.
func (s *Server) fetchAsset(ctx context.Context, project string, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", &uploadProblem{http.StatusBadRequest, "This isn't a web address"}
	}
	if err = checkFetchURL(u); err != nil && !s.fetchAnyPort {
		return "", &uploadProblem{http.StatusBadRequest, err.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", &uploadProblem{http.StatusBadRequest, "This isn't a web address"}
	}
	req.Header.Set("User-Agent", "WrappedBot/1.0 (+"+s.Config.Backend.PublicURL+")")
	req.Header.Set("Accept", "image/*, audio/*;q=0.9")
	res, err := s.fetchClient.Do(req)
	if err != nil {
		if errors.Is(err, errNotPublic) {
			return "", &uploadProblem{http.StatusBadRequest, "This address isn't on the public internet"}
		}
		return "", &uploadProblem{http.StatusBadGateway, "The file couldn't be downloaded: " + shortError(err)}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", &uploadProblem{http.StatusBadGateway, fmt.Sprintf("The address answered with %s instead of the file", res.Status)}
	}
	body := bufio.NewReader(res.Body)
	kind := fileKind(body)
	if kind == "" {
		return "", &uploadProblem{http.StatusUnsupportedMediaType, "This is neither a picture (JPEG, PNG, WebP or GIF) nor a song this website can play. Use a link to the file itself, not to a page that shows it."}
	}
	id := newAssetID(kind)
	if _, err = s.storeAsset(ctx, project, id, body, res.ContentLength); err != nil {
		return "", err
	}
	return id, nil
}

// shortError leaves out the details of a failed download, they only confuse.
func shortError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "it took too long"
	}
	return err.Error()
}
