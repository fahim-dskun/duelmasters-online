package decks

import (
	"duel-masters/game/cards"
	"duel-masters/game/match"
	"encoding/base64"
	"strings"
	"testing"
)

func init() {
	for _, set := range cards.Sets {
		for uid, ctor := range *set {
			if ctor != nil {
				match.AddCard(uid, ctor)
			}
		}
	}
}

func knownCardFromRepo(uid string) bool {
	_, err := match.CardCtor(uid)
	return err == nil
}

func TestPremadeDecksAreValidAndIndependent(t *testing.T) {
	all := ListPremadeDecks()
	if len(all) < 10 {
		t.Fatalf("expected at least 10 pre-made decks, got %d", len(all))
	}

	civCovered := map[string]bool{}
	for _, d := range all {
		if err := ValidateDeckEntries(d.Cards, knownCardFromRepo); err != nil {
			t.Fatalf("premade deck %q invalid: %v", d.ID, err)
		}
		for _, c := range d.Civilizations {
			civCovered[strings.ToLower(c)] = true
		}
		if len(d.FeaturedCards) == 0 {
			t.Fatalf("premade deck %q missing featuredCards", d.ID)
		}
		for _, fc := range d.FeaturedCards {
			if !knownCardFromRepo(fc) {
				t.Fatalf("premade deck %q featured card %s unknown", d.ID, fc)
			}
		}
	}
	for _, civ := range []string{"fire", "water", "light", "darkness", "nature"} {
		if !civCovered[civ] {
			t.Fatalf("civilization %s not covered by premade decks", civ)
		}
	}

	// Mutating a returned template must not mutate canonical template.
	copy1, ok := GetPremadeDeck("shobus-fire")
	if !ok {
		t.Fatal("missing shobus-fire")
	}
	copy1.Cards[0] = "mutated"
	copy2, _ := GetPremadeDeck("shobus-fire")
	if copy2.Cards[0] == "mutated" {
		t.Fatal("template mutation leaked into shared catalog")
	}
}

func TestDeckCodeRoundTripAndValidation(t *testing.T) {
	all := ListPremadeDecks()
	for _, d := range all {
		code1, err := EncodeDeckCode(d.Name, d.Cards)
		if err != nil {
			t.Fatalf("EncodeDeckCode(%s): %v", d.ID, err)
		}
		code2, err := EncodeDeckCode(d.Name, d.Cards)
		if err != nil {
			t.Fatalf("EncodeDeckCode second(%s): %v", d.ID, err)
		}
		if code1 != code2 {
			t.Fatalf("non-deterministic deck code for %s", d.ID)
		}
		if !strings.HasPrefix(code1, DeckCodePrefix) {
			t.Fatalf("expected DM1: prefix, got %s", code1)
		}
		decoded, err := DecodeDeckCode(code1, knownCardFromRepo)
		if err != nil {
			t.Fatalf("DecodeDeckCode(%s): %v", d.ID, err)
		}
		if decoded.Name != d.Name || len(decoded.Cards) != 40 {
			t.Fatalf("decoded mismatch for %s: %+v", d.ID, decoded)
		}
	}

	// Invalid codes rejected
	badCodes := []string{
		"",
		"DM2:AAAA",
		"DM1:",
		"DM1:not-valid-base64!!!",
		DeckCodePrefix + strings.Repeat("A", 3000),
		DeckCodePrefix + base64.RawURLEncoding.EncodeToString([]byte{2, 1, 'A', 1}),
		DeckCodePrefix + base64.RawURLEncoding.EncodeToString([]byte{1, 1, 'A', 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 40}), // qty > 4
	}
	for _, bad := range badCodes {
		if _, err := DecodeDeckCode(bad, knownCardFromRepo); err == nil {
			t.Fatalf("expected error for invalid deck code %q", bad)
		}
	}

	// Unknown card rejected
	unknownUUID := make([]string, 40)
	for i := range unknownUUID {
		unknownUUID[i] = "00000000-0000-0000-0000-000000000099"
	}
	code, err := EncodeDeckCode("Unknown", unknownUUID)
	if err == nil {
		// >4 copies fails EncodeDeckCode; test 10 distinct unknown UUIDs
	}
	var distinctUnknown []string
	for i := 0; i < 10; i++ {
		uid := "00000000-0000-0000-0000-0000000000" + string([]byte{'1' + byte(i/10), '0' + byte(i%10)})
		for c := 0; c < 4; c++ {
			distinctUnknown = append(distinctUnknown, uid)
		}
	}
	code, err = EncodeDeckCode("Unknowns", distinctUnknown)
	if err != nil {
		t.Fatalf("encode unknown uuids: %v", err)
	}
	if _, err := DecodeDeckCode(code, knownCardFromRepo); err == nil {
		t.Fatal("expected unknown card UUID to be rejected")
	}
}
