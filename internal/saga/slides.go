package saga

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/twentyideas/changesaga/internal/coderef"
)

var slideIntents = map[string]bool{
	"orient": true, "explain": true, "compare": true, "trace": true,
	"prove": true, "risk": true, "conclude": true,
}

var slideLayouts = map[string]bool{
	"hero": true, "diagram": true, "before-after": true, "sequence": true,
	"evidence": true, "risk": true, "custom": true,
}

var itemKinds = map[string]bool{
	"node": true, "edge": true, "region": true, "transition": true,
	"statement": true, "risk": true, "metric": true, "example": true, "callout": true,
}

var slideMediaTypes = map[string]bool{
	"image/svg+xml": true, "image/png": true, "image/jpeg": true,
	"image/webp": true, "text/html": true,
}

// loadEmbeddedDecks discovers the independently mergeable flat deck bundles
// under dir: a feature's ___slides/ or the app's ___onboarding/. The Saga
// manifest remains the only identity; deck, slide, and Item URNs are derived
// from its ID, so they are unique across the app.
func loadEmbeddedDecks(root, dir, role string, manifest Manifest, options loadOptions, validation *Validation) ([]*Deck, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []*Deck
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() || !strings.HasSuffix(entry.Name(), EmbeddedDeckSuffix) {
			addIssue(validation, "error", relativePath(root, path), "embedded slide decks must be real <id>.deck directories")
			continue
		}
		decks, loadErr := loadDeckRecords(root, path, appDeckTargets(manifest.ID), options, validation)
		if loadErr != nil {
			return nil, loadErr
		}
		if len(decks) != 1 {
			addIssue(validation, "error", relativePath(root, path), "an embedded deck bundle must contain exactly one deck record")
			continue
		}
		deck := decks[0]
		if strings.TrimSuffix(entry.Name(), EmbeddedDeckSuffix) != deck.ID {
			addIssue(validation, "error", deck.Path, "embedded deck directory must match the deck id")
		}
		validateDeckRole(deck, role, manifest.ID, validation)
		if deck.Deleted {
			continue
		}
		result = append(result, deck)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Rank == result[j].Rank {
			return result[i].Path < result[j].Path
		}
		return result[i].Rank < result[j].Rank
	})
	return result, nil
}

// deckTargets names the deck, slide, and Item URNs of one deck bundle. The
// app's decks are named in the app's URN space; a review's deck is named
// inside its review, so slide IDs never collide across reviews.
type deckTargets struct {
	deck  func(deckID string) string
	slide func(slideID string) string
	item  func(slideID, itemID string) string
}

// namer returns the URN namer the loader recorded for deck, or the app's for
// a deck constructed without one.
func (deck *Deck) namer() deckTargets {
	if deck.targets != nil {
		return *deck.targets
	}
	return appDeckTargets(manifestSagaID(deck.Target))
}

// SlideTarget is the URN of slide id in this deck: an app slide, or a slide
// named inside the review that owns the deck.
func (deck *Deck) SlideTarget(id string) string { return deck.namer().slide(id) }

// ItemTarget is the URN of Item id on slide slideID of this deck.
func (deck *Deck) ItemTarget(slideID, id string) string { return deck.namer().item(slideID, id) }

func appDeckTargets(sagaID string) deckTargets {
	return deckTargets{
		deck:  func(id string) string { return DeckTarget(sagaID, id) },
		slide: func(id string) string { return SlideTarget(sagaID, id) },
		item:  func(slide, id string) string { return ItemTarget(sagaID, slide, id) },
	}
}

func loadDeckRecords(root, recordRoot string, targets deckTargets, options loadOptions, validation *Validation) ([]*Deck, error) {
	entries, err := os.ReadDir(recordRoot)
	if err != nil {
		return nil, err
	}
	var decks []*Deck
	decksByKey := map[string]*Deck{}
	slidesByKey := map[string]*Slide{}
	itemsByKey := map[string]*Item{}
	transactionSlides := map[string]bool{}
	transactionItems := map[string]bool{}
	// A review Item's coverage is written by cover as flat evidence records,
	// whether its slide is hand-written or published by apply-slide, so those
	// records attach to review transaction Items too.
	coveredTransactionItems := map[string]bool{}
	allowedAssets := map[string]bool{}
	regular := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(recordRoot, name)
		diagnostic := relativePath(root, path)
		if severity, issue := flatPathIssue(recordRoot, name); issue != "" {
			addIssue(validation, severity, diagnostic, issue)
		}
		if !flatRegular(entry) {
			addIssue(validation, "error", diagnostic, "slide storage permits only regular files inside a deck bundle")
			continue
		}
		regular[name] = true
		matches := flatDeckName.FindStringSubmatch(name)
		if matches == nil {
			continue
		}
		var value DeckManifest
		if err := readJSON(path, &value); err != nil {
			addIssue(validation, "error", name, err.Error())
			continue
		}
		deck := &Deck{Path: diagnostic, Directory: recordRoot, DeckManifest: value, Target: targets.deck(value.ID), targets: &targets}
		validateDeckManifest(value, name, deck.Target, validation)
		key := FlatTargetKey(deck.Target)
		if matches[2] != key {
			addIssue(validation, "error", name, "deck filename key does not match its stable target")
		}
		if previous := decksByKey[key]; previous != nil {
			addIssue(validation, "error", name, fmt.Sprintf("deck storage key collides with %s", previous.Path))
		}
		decksByKey[key] = deck
		decks = append(decks, deck)
	}

	// A complete-slide transaction is the authoritative representation of its
	// slide. Legacy flat records with the same stable slide target remain as
	// immutable migration history but are not projected after the transaction's
	// single commit record is visible.
	for _, entry := range entries {
		name := entry.Name()
		matches := flatSlideTransactionName.FindStringSubmatch(name)
		if matches == nil || !regular[name] {
			continue
		}
		deck := decksByKey[matches[1]]
		if deck == nil {
			addIssue(validation, "error", name, "slide transaction filename references an unknown deck key")
			continue
		}
		path := filepath.Join(recordRoot, name)
		if info, infoErr := entry.Info(); infoErr != nil || info.Size() > MaxSlideTransactionBytes {
			addIssue(validation, "error", name, fmt.Sprintf("slide transaction exceeds the %d-byte limit", MaxSlideTransactionBytes))
			continue
		}
		var record SlideTransactionRecord
		if err := readJSON(path, &record); err != nil {
			addIssue(validation, "error", name, err.Error())
			continue
		}
		current := validateSlideTransactionRecord(root, recordRoot, name, manifestSagaID(deck.Target), deck, targets, record, validation)
		if current == nil {
			continue
		}
		for _, revision := range record.Revisions {
			allowedAssets[revision.Asset] = true
			for _, item := range revision.Items {
				transactionItems[FlatTargetKey(targets.item(record.SlideID, item.Item.ID))] = true
			}
			if revision.Diagram != nil {
				allowedAssets[revision.Diagram.Source] = true
			}
		}
		heads, _ := record.Heads()
		transactionSlides[FlatTargetKey(targets.slide(record.SlideID))] = true
		publishedSnapshot := current.Snapshot
		current, _ = record.ActiveRevision()
		if current == nil {
			continue
		}
		slide := &Slide{
			Path: relativePath(root, path), Directory: recordRoot, SlideManifest: current.Slide, Target: targets.slide(current.Slide.ID),
			AuthoringSnapshot: publishedSnapshot, AuthoringHeads: heads, AuthoringConflict: len(heads) > 1, AuthoringCreatedAt: current.CreatedAt,
			Diagram: current.Diagram,
		}
		key := FlatTargetKey(slide.Target)
		if matches[2] != key {
			addIssue(validation, "error", name, "slide transaction filename key does not match its stable slide target")
		}
		if previous := slidesByKey[key]; previous != nil {
			addIssue(validation, "error", name, fmt.Sprintf("slide transaction storage key collides with %s", previous.Path))
			continue
		}
		transactionSlides[key] = true
		slidesByKey[key] = slide
		deck.Slides = append(deck.Slides, slide)
		allowedAssets[current.Asset] = true
		for _, transactionItem := range current.Items {
			value := transactionItem.Item
			item := &Item{Path: relativePath(root, path), Directory: recordRoot, ItemManifest: value, Target: targets.item(slide.ID, value.ID), CriterionLinks: append([]CriterionLink{}, transactionItem.CriterionLinks...)}
			item.Code = append([]CodeFile{}, transactionItem.Evidence...)
			for evidenceIndex := range item.Code {
				item.Code[evidenceIndex].Path = relativePath(root, path) + fmt.Sprintf("#items/%s/evidence/%d", item.ID, evidenceIndex)
			}
			item.HasCode = len(item.Code) > 0
			itemKey := FlatTargetKey(item.Target)
			transactionItems[itemKey] = true
			coveredTransactionItems[itemKey] = deck.Role == DeckRoleReview
			itemsByKey[itemKey] = item
			slide.Items = append(slide.Items, item)
		}
	}

	for _, entry := range entries {
		name := entry.Name()
		matches := flatSlideName.FindStringSubmatch(name)
		if matches == nil || !regular[name] {
			continue
		}
		path := filepath.Join(recordRoot, name)
		var value SlideManifest
		if err := readJSON(path, &value); err != nil {
			addIssue(validation, "error", name, err.Error())
			continue
		}
		deck := decksByKey[matches[1]]
		if deck == nil {
			addIssue(validation, "error", name, "slide filename references an unknown deck key")
			continue
		}
		slide := &Slide{Path: relativePath(root, path), Directory: recordRoot, SlideManifest: value, Target: targets.slide(value.ID)}
		validateSlideManifest(value, name, deck.ID, deck.Target, slide.Target, recordRoot, options.outline, validation)
		key := FlatTargetKey(slide.Target)
		if transactionSlides[key] {
			allowedAssets[value.Entrypoint] = true
			continue
		}
		if matches[3] != key {
			addIssue(validation, "error", name, "slide filename key does not match its stable target")
		}
		if previous := slidesByKey[key]; previous != nil {
			addIssue(validation, "error", name, fmt.Sprintf("slide storage key collides with %s", previous.Path))
		}
		slidesByKey[key] = slide
		deck.Slides = append(deck.Slides, slide)
		allowedAssets[value.Entrypoint] = true
	}

	// Items are part of a slide's structural outline, not its potentially large
	// evidence graph. Review targets must remain discoverable even in an outline
	// load so an Item comment or decision cannot make the shell invalid.
	for _, entry := range entries {
		name := entry.Name()
		matches := flatItemName.FindStringSubmatch(name)
		if matches == nil || !regular[name] {
			continue
		}
		if transactionSlides[matches[1]] {
			continue
		}
		path := filepath.Join(recordRoot, name)
		var value ItemManifest
		if err := readJSON(path, &value); err != nil {
			addIssue(validation, "error", name, err.Error())
			continue
		}
		slide := slidesByKey[matches[1]]
		if slide == nil {
			if transactionSlides[matches[1]] {
				continue
			}
			addIssue(validation, "error", name, "item filename references an unknown slide key")
			continue
		}
		item := &Item{Path: relativePath(root, path), Directory: recordRoot, ItemManifest: value, Target: targets.item(slide.ID, value.ID)}
		validateItem(item, slide, validation)
		expected, nameErr := FlatItemFilename(slide.Target, item.Target, value.Rank)
		if nameErr != nil || expected != name {
			addIssue(validation, "error", name, "item filename does not match its parent, rank, and stable target")
		}
		key := FlatTargetKey(item.Target)
		if previous := itemsByKey[key]; previous != nil {
			addIssue(validation, "error", name, fmt.Sprintf("item storage key collides with %s", previous.Path))
		}
		itemsByKey[key] = item
		slide.Items = append(slide.Items, item)
	}

	if !options.outline {
		for _, entry := range entries {
			name := entry.Name()
			matches := flatEvidenceName.FindStringSubmatch(name)
			if matches == nil || !regular[name] {
				continue
			}
			if transactionItems[matches[1]] && !coveredTransactionItems[matches[1]] {
				continue
			}
			item := itemsByKey[matches[1]]
			if item == nil {
				addIssue(validation, "error", name, "evidence filename references an unknown Item key")
				continue
			}
			item.HasCode = true
			if options.skipCoverage {
				continue
			}
			var value CodeFile
			if err := readJSON(filepath.Join(recordRoot, name), &value); err != nil {
				addIssue(validation, "error", name, err.Error())
				continue
			}
			value.Path = relativePath(root, filepath.Join(recordRoot, name))
			validateCodeFile(value, validation)
			item.Code = append(item.Code, value)
		}
	}

	knownRecord := func(name string) bool {
		contentRecord := allowedAssets[name] || regexp.MustCompile(`^24-a-[0-9a-f]{52}\.[a-z0-9]+$`).MatchString(name) || flatDeckName.MatchString(name) || flatSlideName.MatchString(name) ||
			flatItemName.MatchString(name) || flatEvidenceName.MatchString(name) || flatSlideTransactionName.MatchString(name)
		return contentRecord || strings.HasPrefix(name, ".change-saga-stage-") || strings.HasPrefix(name, ".change-saga-write-")
	}
	for _, entry := range entries {
		if !entry.IsDir() && !knownRecord(entry.Name()) {
			addIssue(validation, "error", entry.Name(), "file does not match the compact deck storage contract")
		}
	}

	sort.Slice(decks, func(i, j int) bool {
		if decks[i].Rank == decks[j].Rank {
			return decks[i].Path < decks[j].Path
		}
		return decks[i].Rank < decks[j].Rank
	})
	for _, deck := range decks {
		sort.Slice(deck.Slides, func(i, j int) bool {
			if deck.Slides[i].Rank == deck.Slides[j].Rank {
				return deck.Slides[i].Path < deck.Slides[j].Path
			}
			return deck.Slides[i].Rank < deck.Slides[j].Rank
		})
		for _, slide := range deck.Slides {
			sort.Slice(slide.Items, func(i, j int) bool {
				if slide.Items[i].Rank == slide.Items[j].Rank {
					return slide.Items[i].Path < slide.Items[j].Path
				}
				return slide.Items[i].Rank < slide.Items[j].Rank
			})
			if !options.outline {
				validateSlideComposition(slide, validation)
				if slide.AuthoringSnapshot == "" {
					legacy, err := LegacySlideTransactionRevision(slide)
					if err != nil {
						addIssue(validation, "error", slide.Path, "compute complete-slide migration snapshot: "+err.Error())
					} else {
						slide.AuthoringSnapshot = legacy.Snapshot
						slide.AuthoringHeads = []string{legacy.Snapshot}
					}
				}
			}
		}
	}
	for _, deck := range decks {
		if deck.Deleted {
			if deck.Role == DeckRoleReview || deck.Role == DeckRolePlan || len(deck.Slides) != 0 {
				addIssue(validation, "error", deck.Path, "a deleted deck cannot contain active slides or be a review or plan deck")
			}
			continue
		}
		result := ValidateDeckOverview(deck)
		validation.Issues = append(validation.Issues, result.Issues...)
	}
	return decks, nil
}

// manifestSagaID extracts the Saga ID from a canonical Deck target. Deck
// targets are constructed by this loader, so a malformed value is impossible.
func manifestSagaID(deckTarget string) string {
	parts := strings.Split(deckTarget, ":")
	if len(parts) >= 3 {
		return parts[2]
	}
	return ""
}

func validateDeckManifest(value DeckManifest, path, target string, validation *Validation) {
	if value.Version != DeckRecordVersion || !stableID.MatchString(value.ID) || strings.TrimSpace(value.Title) == "" {
		addIssue(validation, "error", path, "deck requires version 4, a stable id, and a title")
	}
	expected, err := FlatDeckFilename(target, value.Rank)
	if err != nil || expected != path {
		addIssue(validation, "error", path, "deck filename does not match its rank and stable target")
	}
	if value.Role != DeckRoleWaysOfWorking && value.Role != DeckRoleChange && value.Role != DeckRoleOnboarding && value.Role != DeckRoleReview && value.Role != DeckRoleFeatureTheme && value.Role != DeckRoleUX && value.Role != DeckRolePlan {
		addIssue(validation, "error", path, "deck role must be change, ux, onboarding, review, plan, feature-theme, or ways-of-working")
	}
	if validFlatRank(value.Rank) != nil || strings.TrimSpace(value.Objective) == "" || utf8.RuneCountInString(value.Objective) > 240 {
		addIssue(validation, "error", path, "deck rank must fit the portable range and objective must contain 1 to 240 characters")
	}
}

func validateSlideManifest(value SlideManifest, path, deckID, deckTarget, target, dir string, outline bool, validation *Validation) {
	validateFront(value.Front, path, validation)
	if value.Version != DeckRecordVersion || !stableID.MatchString(value.ID) || strings.TrimSpace(value.Title) == "" {
		addIssue(validation, "error", path, "slide requires version 4, a stable id, and a title")
	}
	if value.DeckID != deckID {
		addIssue(validation, "error", path, "slide deck must name its semantic parent")
	}
	expected, err := FlatSlideFilename(deckTarget, target, value.Rank)
	if err != nil || expected != path {
		addIssue(validation, "error", path, "slide filename does not match its parent, rank, and stable target")
	}
	if validFlatRank(value.Rank) != nil || !slideIntents[value.Intent] || !slideLayouts[value.Layout] || !slideMediaTypes[value.MediaType] {
		addIssue(validation, "error", path, "slide requires a portable rank and supported intent, layout, and visual media_type")
	}
	if value.Section != strings.TrimSpace(value.Section) || utf8.RuneCountInString(value.Section) > 80 {
		addIssue(validation, "error", path, "slide section must be trimmed and at most 80 characters")
	}
	if strings.TrimSpace(value.Takeaway) == "" || utf8.RuneCountInString(value.Takeaway) > 180 {
		addIssue(validation, "error", path, "slide takeaway must contain 1 to 180 characters")
	}
	if value.Layout == "custom" && strings.TrimSpace(value.ExceptionRationale) == "" {
		addIssue(validation, "error", path, "custom layout requires exception_rationale")
	}
	extension := filepath.Ext(value.Entrypoint)
	expectedAsset, assetErr := FlatSlideAssetFilename(path, extension)
	if assetErr != nil || expectedAsset != value.Entrypoint {
		addIssue(validation, "error", path, "slide entrypoint must be the compact asset paired with its manifest")
	}
	component := FragmentManifest{Version: CurrentVersion, ID: value.ID, Title: value.Title, MediaType: value.MediaType, Entrypoint: value.Entrypoint, Order: value.Rank}
	validateFragmentManifestMode(component, path, dir, !outline, validation)
}

func validateItem(item *Item, slide *Slide, validation *Validation) {
	if item.Documentation != nil && !ValidDocumentationLink(manifestSagaID(item.Target), *item.Documentation) {
		addIssue(validation, "error", item.Path, "documentation requires a canonical Component, System or data-entity target and its exact revision URN")
	}
	for _, problem := range ItemSelectionProblems(manifestSagaID(item.Target), item.ItemManifest) {
		addIssue(validation, "error", item.Path, problem)
	}

	if item.Version != DeckRecordVersion || !ValidMarkdownAnchor(item.ID) || !itemKinds[item.Kind] || strings.TrimSpace(item.Label) == "" {
		addIssue(validation, "error", item.Path, "item requires version 4, a lowercase stable id, a supported kind, and a label")
	}
	if item.SlideID != slide.ID {
		addIssue(validation, "error", item.Path, "item slide must name its semantic parent")
	}
	if strings.TrimSpace(item.Description) == "" {
		addIssue(validation, "error", item.Path, "item description is required as its non-visual equivalent")
	}
	if validFlatRank(item.Rank) != nil {
		addIssue(validation, "error", item.Path, "item rank must fit the portable range")
	}
	if utf8.RuneCountInString(item.Label) > 100 || utf8.RuneCountInString(item.Description) > 240 {
		addIssue(validation, "error", item.Path, "item label and description exceed the 100/240 character density limits")
	}
	if item.Kind == "callout" {
		if strings.TrimSpace(item.Body) == "" || utf8.RuneCountInString(item.Body) > 240 {
			addIssue(validation, "error", item.Path, "callout item body must contain 1 to 240 characters")
		}
		if item.Placement != "" && item.Placement != "top" && item.Placement != "right" && item.Placement != "bottom" && item.Placement != "left" && item.Placement != "overlay" {
			addIssue(validation, "error", item.Path, "callout placement is not supported")
		}
		if item.Leader != "" && item.Leader != "none" && item.Leader != "line" && item.Leader != "arrow" {
			addIssue(validation, "error", item.Path, "callout leader is not supported")
		}
	} else if item.About != "" || item.Body != "" || item.Placement != "" || item.Leader != "" {
		addIssue(validation, "error", item.Path, "about, body, placement, and leader are callout-only fields")
	}
	legacy := Landmark{Path: item.Path, Directory: item.Directory, Version: CurrentVersion, ID: item.ID, Label: item.Label, Description: item.Description, Selector: item.Selector, Hotspot: item.Hotspot}
	fragment := &Fragment{Directory: slide.Directory, ID: slide.ID, MediaType: slide.MediaType, Entrypoint: slide.Entrypoint}
	firstSelectorIssue := len(validation.Issues)
	validateLandmark(legacy, fragment, validation, item.Selector.Type == "element" && inactiveDiagramElement(slide, item.Selector.ElementID))
	for index := firstSelectorIssue; index < len(validation.Issues); index++ {
		validation.Issues[index].Message = strings.NewReplacer("landmark", "item", "fragment", "slide").Replace(validation.Issues[index].Message)
	}
}

func validateSlideComposition(slide *Slide, validation *Validation) {
	if len(slide.Items) == 0 {
		// A new slide is work in progress until its Items are added, so an
		// empty slide is reported once and never makes the Saga invalid.
		addIssue(validation, "warning", slide.Path, "slide has no semantic Items yet; add an Item for every meaningful node, edge, region, transition, and callout")
	}
	if len(slide.Items) > 7 {
		severity := "error"
		if slide.Layout == "custom" && strings.TrimSpace(slide.ExceptionRationale) != "" {
			severity = "warning"
		}
		addIssue(validation, severity, slide.Path, "standard slide layouts allow at most 7 semantic items; split the slide or use a justified custom layout")
	}
	items := map[string]*Item{}
	for _, item := range slide.Items {
		items[item.ID] = item
	}
	seen := map[string]bool{}
	for _, id := range slide.ReadingOrder {
		if seen[id] {
			addIssue(validation, "error", slide.Path, fmt.Sprintf("reading_order repeats item %q", id))
		} else if items[id] == nil {
			addIssue(validation, "error", slide.Path, fmt.Sprintf("reading_order references unknown item %q", id))
		}
		seen[id] = true
	}
	for _, item := range slide.Items {
		if !seen[item.ID] {
			addIssue(validation, "error", item.Path, "every semantic item must appear in slide reading_order")
		}
		if item.Kind == "callout" && item.About != "" {
			if item.About == item.ID || items[item.About] == nil {
				addIssue(validation, "error", item.Path, "callout about must name a different item on the same slide")
			}
		}
	}
}

// projectDecks lets the established review/evidence plumbing address deck,
// slide, and Item targets through the section model.
func projectDecks(manifest Manifest, decks []*Deck) *Section {
	root := &Section{Kind: "saga", ID: manifest.ID + "-root", Title: manifest.Title, Target: SagaTarget(manifest.ID)}
	for _, deck := range decks {
		root.Children = append(root.Children, ProjectDeck(deck))
	}
	return root
}

// ProjectDeck addresses one deck's slides and Items through the section model:
// the deck as a section, each slide as a fragment, and each Item as one of its
// landmarks. A review deck is projected the same way so it can be navigated.
func ProjectDeck(deck *Deck) *Section {
	section := &Section{Path: deck.Path, Kind: "deck", ID: deck.ID, Title: deck.Title, Order: deck.Rank, Target: deck.Target}
	{
		for _, slide := range deck.Slides {
			meta := slide.SlideManifest
			fragment := &Fragment{
				Path: slide.Path, Directory: slide.Directory, ID: slide.ID, Title: slide.Title, MediaType: slide.MediaType,
				Entrypoint: slide.Entrypoint, Order: slide.Rank, Target: slide.Target, SlideMeta: &meta, Diagram: slide.Diagram, DeckRole: deck.Role,
				AuthoringSnapshot: slide.AuthoringSnapshot, AuthoringHeads: append([]string{}, slide.AuthoringHeads...), AuthoringConflict: slide.AuthoringConflict, AuthoringCreatedAt: slide.AuthoringCreatedAt,
			}
			for _, item := range slide.Items {
				meta := item.ItemManifest
				fragment.Landmarks = append(fragment.Landmarks, Landmark{Path: item.Path, Directory: item.Directory, Version: item.Version, ID: item.ID, Label: item.Label, Description: item.Description, Selector: item.Selector, Hotspot: item.Hotspot, Target: item.Target, Code: item.Code, CriterionLinks: append([]CriterionLink{}, item.CriterionLinks...), HasCode: item.HasCode, ItemMeta: &meta})
				fragment.HasCode = fragment.HasCode || item.HasCode
			}
			section.Fragments = append(section.Fragments, fragment)
		}
	}
	return section
}

// validateDeckRole enforces what each deck location may hold. A feature's
// implementation or UX deck owns scoped code evidence and keeps Item.Record empty;
// its separate Documentation pin never transfers evidence. The onboarding deck
// explains the app, so every Item
// references a persona, feature, or story record and owns no code evidence.
func validateDeckRole(deck *Deck, role, sagaID string, validation *Validation) {
	// A feature's slides hold its implementation deck and any UX flows beside
	// it; both follow the implementation Item rules.
	if role == DeckRoleChange && deck.Role == DeckRoleUX {
		role = DeckRoleUX
	}
	if deck.Role != role {
		addIssue(validation, "error", deck.Path, fmt.Sprintf("a deck in this location must use role %s", role))
	}
	for _, slide := range deck.Slides {
		for _, item := range slide.Items {
			if item.Documentation != nil {
				if role == DeckRoleOnboarding || !ValidDocumentationLink(sagaID, *item.Documentation) {
					addIssue(validation, "error", item.Path, "documentation must pin a Component, System or data-entity revision on an implementation or review Item")
				}
			}
			switch role {
			case DeckRoleReview:
				// A review Item may reference the code the change touched,
				// a Saga record to open beside it, both, or neither.
				if item.Record != "" && !validReviewRecordReference(sagaID, item.Record) {
					addIssue(validation, "error", item.Path, "review item record must be a canonical record URN of this Saga")
				}
			case DeckRolePlan:
				if item.Record != "" && !validPlanRecordReference(sagaID, deck, item.Record) {
					addIssue(validation, "error", item.Path, "plan item record must be a story URN of this Saga or a task of this plan")
				}
				if item.HasCode || len(item.CriterionLinks) > 0 {
					addIssue(validation, "error", item.Path, "a plan describes intended work; its items own no code evidence or criterion links, and its tasks carry code references")
				}
			case DeckRoleWaysOfWorking:
				if item.Record != "" || len(item.CriterionLinks) > 0 || item.Documentation != nil {
					addIssue(validation, "error", item.Path, "Ways of Working Items explain process with optional exact code references; they do not own implementation criteria or record/documentation pins")
				}
			case DeckRoleFeatureTheme:
				if item.Record != "" && !validRecordReference(sagaID, item.Record) {
					addIssue(validation, "error", item.Path, "theme item record must be a canonical persona, feature, or story URN of this Saga")
				}
				if len(item.CriterionLinks) > 0 {
					addIssue(validation, "error", item.Path, "theme rationale does not establish implementation criterion coverage")
				}
			case DeckRoleOnboarding:
				if !validRecordReference(sagaID, item.Record) {
					addIssue(validation, "error", item.Path, "onboarding item record must be a canonical persona, feature, or story URN of this Saga")
				}
				if item.HasCode {
					addIssue(validation, "error", item.Path, "onboarding items reference records, not code evidence")
				}
			default:
				if item.Record != "" {
					addIssue(validation, "error", item.Path, "record is an onboarding-only field; implementation items reference code")
				}
			}
		}
	}
}

// RecordReferenceKinds are the record kinds an onboarding Item may reference.
var RecordReferenceKinds = []string{"persona", "feature", "story"}

// ReviewRecordReferenceKinds are the documentation records a review Item may
// reference so a reviewer can open them beside the change.
var ReviewRecordReferenceKinds = []string{"persona", "feature", "story", "test-case", "deck", "slide", "chapter", "section", "fragment"}

func validReviewRecordReference(sagaID, value string) bool {
	return validRecordOfKinds(sagaID, value, ReviewRecordReferenceKinds) || validTaskReference(sagaID, value)
}

// validTaskReference reports whether value names a Task of a Plan. A review Item
// naming one says the review delivers it, which is what compares the two.
func validTaskReference(sagaID, value string) bool {
	planID := PlanIDOf(value)
	if planID == "" {
		return false
	}
	id, found := strings.CutPrefix(value, PlanTarget(sagaID, planID)+":task:")
	return found && ValidID(id)
}

func validRecordReference(sagaID, value string) bool {
	return validRecordOfKinds(sagaID, value, RecordReferenceKinds)
}

func validRecordOfKinds(sagaID, value string, kinds []string) bool {
	for _, kind := range kinds {
		prefix := "urn:change-saga:" + sagaID + ":" + kind + ":"
		if id := strings.TrimPrefix(value, prefix); id != value && stableID.MatchString(id) {
			return true
		}
	}
	return false
}

// ValidDocumentationLink checks syntax only; inventory readers report missing,
// retired, stale and conflicted targets separately without rewriting old pins.
func ValidDocumentationLink(sagaID string, link DocumentationLink) bool {
	return ValidPinOfKinds(sagaID, link, DocumentationKinds...)
}

// DocumentationKinds are the inventory kinds an Item may document. ERD roots
// and overlays are views over data entities, not Item documentation targets.
var DocumentationKinds = []string{"component", "system", "data-entity"}

// ValidPinOfKinds checks exact target/revision syntax for the named kinds.
func ValidPinOfKinds(sagaID string, link DocumentationLink, kinds ...string) bool {
	if !validRecordOfKinds(sagaID, link.Target, kinds) {
		return false
	}
	if strings.HasPrefix(link.Revision, "sha256:") && len(link.Revision) == 71 {
		_, err := hex.DecodeString(strings.TrimPrefix(link.Revision, "sha256:"))
		return err == nil
	}
	prefix := link.Target + ":revision:"
	id := strings.TrimPrefix(link.Revision, prefix)
	return id != link.Revision && stableID.MatchString(id)
}

// ItemSelectionProblems checks the syntax of an Item's saved view and
// selections. Hop declarations, evidence IDs and subset containment need the
// inventory and are checked by its readers and writers.
func ItemSelectionProblems(sagaID string, item ItemManifest) []string {
	problems := []string{}
	if item.DocumentationView != "" && (item.Documentation == nil || !coderef.ValidCommit(item.DocumentationView)) {
		problems = append(problems, "documentation_view requires documentation and a full commit object name")
	}
	if len(item.Selections) == 0 {
		return problems
	}
	if item.Documentation == nil {
		return append(problems, "selections require a documentation pin")
	}
	if len(item.Selections) > MaxItemSelections {
		return append(problems, fmt.Sprintf("an Item has at most %d selections", MaxItemSelections))
	}
	seen := map[string]bool{}
	for _, selection := range item.Selections {
		label := "selection " + selection.ID
		if !stableID.MatchString(selection.ID) || seen[selection.ID] {
			problems = append(problems, label+": requires a unique stable id")
		}
		seen[selection.ID] = true
		if len(selection.Path) == 0 || len(selection.Path) > MaxSelectionPath || selection.Path[0] != *item.Documentation {
			problems = append(problems, fmt.Sprintf("%s: path must start at the documentation pin and contain 1 to %d hops", label, MaxSelectionPath))
		}
		for _, hop := range selection.Path {
			if !ValidDocumentationLink(sagaID, hop) {
				problems = append(problems, label+": every hop must pin a Component, System or data-entity revision")
				break
			}
		}
		if !stableID.MatchString(selection.Evidence) {
			problems = append(problems, label+": evidence must name a stable evidence id")
		}
		if coderef.Validate(selection.Code) != nil || selection.Code.WholeFile() || strings.TrimSpace(selection.Code.Note) == "" {
			problems = append(problems, label+": code must be an exact line range with digest and note")
		}
	}
	return problems
}
