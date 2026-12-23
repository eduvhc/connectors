package client

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const maxPages = 500

var errPageLoop = errors.New("pagination loop: the service repeated a page link")

type pager struct {
	base  *url.URL
	seen  map[string]struct{}
	pages int
}

func newPager(base string) (*pager, error) {
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("invalid base URL %q", base)
	}
	return &pager{base: parsed, seen: map[string]struct{}{}}, nil
}

func (p *pager) visit(target string) error {
	if _, repeated := p.seen[target]; repeated {
		return errPageLoop
	}
	p.pages++
	if p.pages > maxPages {
		return fmt.Errorf("stopped after %d pages", maxPages)
	}
	p.seen[target] = struct{}{}
	return nil
}

func (p *pager) next(link string) (string, error) {
	if link == "" {
		return "", nil
	}
	if !strings.Contains(link, "://") {
		return strings.TrimRight(p.base.String(), "/") + "/" + strings.TrimLeft(link, "/"), nil
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Scheme != p.base.Scheme || !strings.EqualFold(parsed.Host, p.base.Host) {
		return "", fmt.Errorf("page link points outside %s://%s and was not followed", p.base.Scheme, p.base.Host)
	}
	return link, nil
}
