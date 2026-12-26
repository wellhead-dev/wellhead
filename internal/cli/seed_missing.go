package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/wellhead-dev/wellhead/internal/manifest"
	"github.com/wellhead-dev/wellhead/internal/prompt"
	"github.com/wellhead-dev/wellhead/internal/spec"
	"github.com/wellhead-dev/wellhead/internal/vault"
)

type syncing struct {
	es    map[string]any
	since time.Time
}

func (s *seeder) missing(ctx context.Context, items []map[string]any) (int, error) {
	var notSeeded []string
	var waiting []syncing
	skipped := map[string]int{}
	seeded, invalid, code := 0, 0, 0
	var stop error
	for _, es := range items {
		reason, unresolved, err := s.skip(ctx, es)
		if err != nil {
			stop, code = err, 2
			break
		}
		if reason != "" {
			skipped[reason]++
			if unresolved {
				code = 2
			}
			continue
		}
		if len(s.policy.Evaluate(es)) > 0 {
			invalid++
			continue
		}
		wrote, c, err := s.one(ctx, es)
		if err != nil {
			if errors.Is(err, prompt.ErrCancelled) || ctx.Err() != nil || c == 2 && !errors.Is(err, vault.ErrPermissionDenied) {
				stop, code = err, max(code, c)
				if errors.Is(err, prompt.ErrCancelled) {
					stop = fmt.Errorf("cancelled at %s; nothing written for it or for what follows", manifest.Ref(es))
				}
				break
			}
			_, _ = fmt.Fprintf(s.d.Stderr, "  not seeded: %v\n", s.secrets.Error(err))
			notSeeded = append(notSeeded, manifest.Ref(es))
			code = max(code, c)
			continue
		}
		if !wrote {
			continue
		}
		seeded++
		if s.cluster == nil || s.noSync {
			continue
		}
		since := s.d.Now()
		if err := forceSync(ctx, s.cluster, namespace(es), name(es), since); err != nil {
			_, _ = fmt.Fprintf(s.d.Stderr, "  %v\n", s.secrets.Error(err))
			code = max(code, 1)
			continue
		}
		waiting = append(waiting, syncing{es: es, since: since})
	}
	for _, w := range waiting {
		if ctx.Err() != nil {
			break
		}
		if err := waitReady(ctx, s.d, s.cluster, namespace(w.es), name(w.es), w.since, s.timeout); err != nil {
			_, _ = fmt.Fprintf(s.d.Stderr, "  %v\n", s.secrets.Error(err))
			code = max(code, 1)
		}
	}
	for _, reason := range sortedKeys(skipped) {
		_, _ = fmt.Fprintf(s.d.Stderr, "skipped %d ExternalSecrets: %s\n", skipped[reason], reason)
	}
	if invalid > 0 {
		_, _ = fmt.Fprintf(s.d.Stderr, "skipped %d ExternalSecrets: they do not meet spec %s; wellhead lint says why\n", invalid, s.policy.SpecVersion)
		code = max(code, 1)
	}
	_, _ = fmt.Fprintf(s.d.Stderr, "%d ExternalSecrets, %d seeded", len(items), seeded)
	if len(notSeeded) > 0 {
		_, _ = fmt.Fprintf(s.d.Stderr, ", %d not seeded: %s", len(notSeeded), strings.Join(notSeeded, ", "))
	}
	_, _ = fmt.Fprintln(s.d.Stderr)
	if seeded > 0 && s.cluster == nil {
		_, _ = fmt.Fprintln(s.d.Stderr, "not synced: seed read the manifests, not the cluster")
	}
	return code, stop
}

func (s *seeder) skip(ctx context.Context, es map[string]any) (string, bool, error) {
	_, reason, err := s.stores.vault(ctx, es)
	var notGiven *storeNotGivenError
	if errors.As(err, &notGiven) {
		return notGiven.Error(), true, nil
	}
	if err != nil || reason != "" {
		return reason, false, err
	}
	switch spec.Origin(spec.Annotations(es)[spec.Prefix+"origin"]) {
	case spec.Minted:
		return "minted: a controller writes them, not a person", false, nil
	case spec.Projected:
		return "projected: another ExternalSecret owns their path", false, nil
	}
	return "", false, nil
}
