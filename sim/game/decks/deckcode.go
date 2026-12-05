package decks

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	DeckCodePrefix    = "DM1:"
	deckCodeVersion   = 1
	maxDeckCodeLength = 2048
	maxDeckRawBytes   = 1024
	maxDeckNameBytes  = 50
)

type DecodedDeck struct {
	Version int      `json:"version"`
	Name    string   `json:"name"`
	Cards   []string `json:"cards"`
}

func parseUUIDBytes(uid string) ([16]byte, error) {
	var out [16]byte
	clean := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(uid)), "-", "")
	if len(clean) != 32 {
		return out, fmt.Errorf("invalid card UUID %q", uid)
	}
	if _, err := hex.Decode(out[:], []byte(clean)); err != nil {
		return out, fmt.Errorf("invalid card UUID %q: %w", uid, err)
	}
	return out, nil
}

func formatUUIDBytes(b []byte) string {
	h := hex.EncodeToString(b[:16])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

func normalizeDeckName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "Imported Deck", nil
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", errors.New("deck name contains invalid control characters")
		}
	}
	if len(trimmed) > maxDeckNameBytes && utf8.RuneCountInString(trimmed) > maxDeckNameBytes {
		return "", fmt.Errorf("deck name exceeds %d characters", maxDeckNameBytes)
	}
	if len([]byte(trimmed)) > maxDeckNameBytes {
		// Truncate cleanly at rune boundary only when byte length exceeds limit.
		var sb strings.Builder
		for _, r := range trimmed {
			if sb.Len()+utf8.RuneLen(r) > maxDeckNameBytes {
				break
			}
			sb.WriteRune(r)
		}
		return strings.TrimSpace(sb.String()), nil
	}
	return trimmed, nil
}

// EncodeDeckCode produces a deterministic, compact DM1: deck sharing string.
// Format: [version=1 (1B)] [nameLen (1B)] [name UTF-8] [entryCount (1B)]
// followed by entryCount entries sorted by UUID: [uuid (16B)] [qty (1B)].
func EncodeDeckCode(name string, cards []string) (string, error) {
	if len(cards) != 40 {
		return "", fmt.Errorf("deck must contain exactly 40 cards (got %d)", len(cards))
	}
	cleanName, err := normalizeDeckName(name)
	if err != nil {
		return "", err
	}
	counts := make(map[string]int, len(cards))
	for _, raw := range cards {
		uid := strings.ToLower(strings.TrimSpace(raw))
		if _, err := parseUUIDBytes(uid); err != nil {
			return "", err
		}
		counts[uid]++
		if counts[uid] > 4 {
			return "", fmt.Errorf("card %s exceeds 4 copies", uid)
		}
	}
	uids := make([]string, 0, len(counts))
	for uid := range counts {
		uids = append(uids, uid)
	}
	sort.Strings(uids)

	nameBytes := []byte(cleanName)
	buf := make([]byte, 0, 3+len(nameBytes)+len(uids)*17)
	buf = append(buf, deckCodeVersion, byte(len(nameBytes)))
	buf = append(buf, nameBytes...)
	buf = append(buf, byte(len(uids)))
	for _, uid := range uids {
		ub, _ := parseUUIDBytes(uid)
		buf = append(buf, ub[:]...)
		buf = append(buf, byte(counts[uid]))
	}
	return DeckCodePrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// DecodeDeckCode parses and validates an untrusted DM1: deck code.
func DecodeDeckCode(raw string, knownCard func(uid string) bool) (*DecodedDeck, error) {
	code := strings.TrimSpace(raw)
	if code == "" {
		return nil, errors.New("deck code is empty")
	}
	if len(code) > maxDeckCodeLength {
		return nil, errors.New("deck code exceeds maximum allowed length")
	}
	if !strings.HasPrefix(code, DeckCodePrefix) {
		return nil, errors.New("unsupported deck code format (expected DM1: prefix)")
	}
	encoded := strings.TrimPrefix(code, DeckCodePrefix)
	if encoded == "" {
		return nil, errors.New("deck code payload is empty")
	}
	if base64.RawURLEncoding.DecodedLen(len(encoded)) > maxDeckRawBytes {
		return nil, errors.New("deck code payload exceeds maximum size")
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("invalid base64url encoding in deck code")
	}
	if len(data) < 4 || len(data) > maxDeckRawBytes {
		return nil, errors.New("malformed deck code payload")
	}
	if data[0] != deckCodeVersion {
		return nil, fmt.Errorf("unsupported deck code version %d", data[0])
	}
	nameLen := int(data[1])
	if nameLen > maxDeckNameBytes || 2+nameLen+1 > len(data) {
		return nil, errors.New("malformed deck name in deck code")
	}
	rawName := string(data[2 : 2+nameLen])
	if !utf8.ValidString(rawName) {
		return nil, errors.New("deck name is not valid UTF-8")
	}
	cleanName, err := normalizeDeckName(rawName)
	if err != nil {
		return nil, err
	}
	entryCount := int(data[2+nameLen])
	expectedLen := 3 + nameLen + entryCount*17
	if entryCount < 1 || entryCount > 40 || len(data) != expectedLen {
		return nil, errors.New("malformed card list in deck code")
	}

	offset := 3 + nameLen
	cards := make([]string, 0, 40)
	seen := make(map[string]bool, entryCount)
	for i := 0; i < entryCount; i++ {
		uid := formatUUIDBytes(data[offset : offset+16])
		qty := int(data[offset+16])
		offset += 17
		if qty < 1 || qty > 4 {
			return nil, fmt.Errorf("invalid card quantity %d in deck code", qty)
		}
		if seen[uid] {
			return nil, errors.New("duplicate card entry in deck code")
		}
		seen[uid] = true
		if knownCard != nil && !knownCard(uid) {
			return nil, fmt.Errorf("unknown card UUID %s in deck code", uid)
		}
		for c := 0; c < qty; c++ {
			cards = append(cards, uid)
		}
	}
	if len(cards) != 40 {
		return nil, fmt.Errorf("deck code must contain exactly 40 cards (found %d)", len(cards))
	}
	return &DecodedDeck{
		Version: deckCodeVersion,
		Name:    cleanName,
		Cards:   cards,
	}, nil
}
