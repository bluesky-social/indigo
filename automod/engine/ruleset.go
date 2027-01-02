package engine

import (
	"bytes"
	"fmt"
	"mime"
	"strings"

	appbsky "github.com/bluesky-social/indigo/api/bsky"
	lexutil "github.com/bluesky-social/indigo/lex/util"

	"golang.org/x/sync/errgroup"
)

var DEFAULT_BLOB_PROCESSING_CONCURRENCY = 8

// Holds configuration of which rules of various types should be run, and helps dispatch events to those rules.
type RuleSet struct {
	PostRules         []PostRuleFunc
	ProfileRules      []ProfileRuleFunc
	RecordRules       []RecordRuleFunc
	RecordDeleteRules []RecordRuleFunc
	IdentityRules     []IdentityRuleFunc
	AccountRules      []AccountRuleFunc
	BlobRules         []BlobRuleFunc // Require every blob, regardless of its declared type.
	ImageBlobRules    []BlobRuleFunc // Only process blobs declared as image/*.
	OzoneEventRules   []OzoneEventRuleFunc
}

// Executes all the various record-related rules. Only dispatches execution, does no other de-dupe or pre/post processing.
func (r *RuleSet) CallRecordRules(c *RecordContext) error {
	// first the generic rules
	for _, f := range r.RecordRules {
		err := f(c)
		if err != nil {
			c.Logger.Error("record rule execution failed", "err", err)
		}
	}
	// then any record-type-specific rules
	switch c.RecordOp.Collection.String() {
	case "app.bsky.feed.post":
		var post appbsky.FeedPost
		if err := post.UnmarshalCBOR(bytes.NewReader(c.RecordOp.RecordCBOR)); err != nil {
			return fmt.Errorf("failed to parse app.bsky.feed.post record: %v", err)
		}
		for _, f := range r.PostRules {
			err := f(c, &post)
			if err != nil {
				c.Logger.Error("post rule execution failed", "err", err)
			}
		}
	case "app.bsky.actor.profile":
		var profile appbsky.ActorProfile
		if err := profile.UnmarshalCBOR(bytes.NewReader(c.RecordOp.RecordCBOR)); err != nil {
			return fmt.Errorf("failed to parse app.bsky.actor.profile record: %v", err)
		}
		for _, f := range r.ProfileRules {
			err := f(c, &profile)
			if err != nil {
				c.Logger.Error("profile rule execution failed", "err", err)
			}
		}
	}
	// then blob rules, if any
	if len(r.BlobRules) == 0 && len(r.ImageBlobRules) == 0 {
		return nil
	}
	err := r.fetchAndProcessBlobs(c)
	if err != nil {
		c.Logger.Error("failed to fetch and process blobs", "err", err)
	}

	return nil
}

// NOTE: this will probably be removed and merged in to `CallRecordRules`
func (r *RuleSet) CallRecordDeleteRules(c *RecordContext) error {
	for _, f := range r.RecordDeleteRules {
		err := f(c)
		if err != nil {
			c.Logger.Error("record delete rule execution failed", "err", err)
		}
	}
	return nil
}

// Executes rules for identity update events.
func (r *RuleSet) CallIdentityRules(c *AccountContext) error {
	for _, f := range r.IdentityRules {
		err := f(c)
		if err != nil {
			c.Logger.Error("identity rule execution failed", "err", err)
		}
	}
	return nil
}

// Executes rules for account update events.
func (r *RuleSet) CallAccountRules(c *AccountContext) error {
	for _, f := range r.AccountRules {
		err := f(c)
		if err != nil {
			c.Logger.Error("account rule execution failed", "err", err)
		}
	}
	return nil
}

func (r *RuleSet) CallOzoneEventRules(c *OzoneEventContext) error {
	for _, f := range r.OzoneEventRules {
		err := f(c)
		if err != nil {
			c.Logger.Error("ozone event rule execution failed", "err", err)
		}
	}
	return nil
}

// A media range or an explicit unknown type is not a concrete declaration.
// Keep fetching uncertain blobs even when only image rules are enabled.
func knownNonImage(declared string) bool {
	if strings.HasPrefix(declared, "image/") {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(declared)
	if err != nil || strings.Contains(mediaType, "*") {
		return false
	}
	kind, subtype, ok := strings.Cut(mediaType, "/")
	return ok && kind != "image" && kind != "unknown" && subtype != "unknown"
}

// high-level helper for fetching and processing blobs concurrently
func (r *RuleSet) fetchAndProcessBlobs(c *RecordContext) error {

	blobs, err := c.Blobs()
	if err != nil {
		return fmt.Errorf("failed to extract blobs from record: %w", err)
	}
	if len(blobs) == 0 {
		return nil
	}

	concurrency := c.engine.Config.BlobProcessingConcurrency
	if concurrency == 0 {
		concurrency = DEFAULT_BLOB_PROCESSING_CONCURRENCY
	}

	var wg errgroup.Group
	wg.SetLimit(concurrency)
	for _, blob := range blobs {
		if len(r.BlobRules) == 0 && knownNonImage(blob.MimeType) {
			continue
		}
		wg.Go(func() error {
			data, err := c.fetchBlob(blob)
			if err != nil {
				return err
			}
			return r.processBlob(c, blob, data)
		})
	}
	return wg.Wait()
}

func (r *RuleSet) processBlob(c *RecordContext, blob lexutil.LexBlob, data []byte) error {

	// note that this errgroup.Group is *not* bounded: it runs all blob rules in parallel
	var wg errgroup.Group
	run := func(rules []BlobRuleFunc) {
		for _, rule := range rules {
			wg.Go(func() error {
				return rule(c, blob, data)
			})
		}
	}
	run(r.BlobRules)
	if strings.HasPrefix(blob.MimeType, "image/") {
		run(r.ImageBlobRules)
	}

	return wg.Wait()
}
