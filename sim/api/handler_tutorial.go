package api

import (
	"duel-masters/game/decks"
	"duel-masters/game/match"
	"net/http"
	"strings"
	"time"
)

type startTutorialRequest struct {
	LessonID string `json:"lessonId"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
}

type startTutorialResponse struct {
	MatchID   string `json:"matchId"`
	DuelToken string `json:"duelToken"`
	LessonID  string `json:"lessonId"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	Avatar    string `json:"avatar"`
}

func (api *API) startTutorialHandler(w http.ResponseWriter, r *http.Request) {
	if lobbyRateLimited(w, r, "start-tutorial", 60, 10*time.Minute) {
		return
	}
	if !api.botsEnabled() {
		write(w, http.StatusServiceUnavailable, Json{"message": "Bot opponents are currently disabled"})
		return
	}
	var body startTutorialRequest
	if !decodeLobbyJSON(w, r, &body) {
		return
	}
	lessonID := strings.TrimSpace(strings.ToLower(body.LessonID))
	if lessonID == "" {
		write(w, http.StatusBadRequest, Json{"message": "lessonId is required"})
		return
	}

	username, err := normalizeUsername(body.Username)
	if err != nil {
		username = "Duelist"
	}
	avatar := normalizeAvatar(body.Avatar)
	if acc, ok := api.optionalAuthenticatedUser(r); ok {
		if body.Username == "" {
			username = acc.DisplayName
		}
		if body.Avatar == "" && acc.AvatarID != "" {
			avatar = normalizeAvatar(acc.AvatarID)
		}
	}

	if len(api.matchSystem.Matches.Iter()) >= api.cfg.MaxActiveMatches {
		write(w, http.StatusServiceUnavailable, Json{"message": "Server match capacity reached; please try again shortly"})
		return
	}

	humanDeck, _ := decks.GetPremadeDeck("shobus-fire")
	botDeck, _ := decks.GetPremadeDeck("kokujos-darkness")
	lightDeck, _ := decks.GetPremadeDeck("solar-sentinel")
	natureDeck, _ := decks.GetPremadeDeck("twin-swarm")
	multiDeck, _ := decks.GetPremadeDeck("hard-silence")

	pDeck := humanDeck.Cards
	bDeck := botDeck.Cards
	botName := "Academy Instructor Bot"
	botDiff := "beginner"
	title := "Duel Masters Academy"

	var playerSetup *match.ScriptedOpening
	var botSetup *match.ScriptedOpening

	const (
		uidBrawlerZyler = "5370bad9-1260-455e-8120-ea89badc7eaf"
		uidBraidClaw    = "c5a869f4-a959-4667-a352-92df5369e0b9"
		uidCrimsonHam   = "87a102b5-71fd-410a-a8f0-c35182217f08"
		uidBronzeArm    = "015fd6bb-37a9-45cf-bb6b-a5497412b880"
		uidBarkwhip     = "48ab3f2b-4ae3-41a4-ae6f-61b49c958bdb"
		uidMightyShout  = "0e26fe1a-a9d1-4c78-80e9-7f4cc0e4c1c8"
		uidAquaHulcus   = "57eeb3c3-2561-4841-a381-2e50d17533d1"
		uidSpiralGate   = "be80f0e8-05b7-4914-916a-f24d5e616ea8"
		uidEmeraldGrass = "ecd1ae69-4f63-4e8d-a3f4-9a5c81f98a20"
		uidLaUraGiga    = "c05fe45d-690e-4856-bddb-5f46154e57e5"
		uidHolyAwe      = "0ec572b0-ffaf-4abd-a540-ba26c98aacc5"
		uidTerrorPit    = "5883180e-d88c-4f24-b17c-f5a837420147"
		uidTajimal      = "1136d769-2ddf-4e56-ab54-6ed02e270452"
		uidEstol        = "7b30a97f-ff81-40bc-b7c5-9532a2e1ae85"
		uidBurningMane  = "1d72eb3e-5185-449a-a16f-391bd2338343"
	)

	switch lessonID {
	case "mana-charging":
		title = "Mana Charging & Turn Flow"
		playerSetup = &match.ScriptedOpening{
			Hand: []string{uidBraidClaw, uidBrawlerZyler, uidCrimsonHam, uidBronzeArm, uidBurningMane},
		}
	case "summoning-attacking":
		title = "Summoning Creatures & Attacking"
		playerSetup = &match.ScriptedOpening{
			Hand: []string{uidBrawlerZyler, uidBraidClaw, uidCrimsonHam, uidMightyShout, uidBronzeArm},
			Mana: []string{uidCrimsonHam, uidBraidClaw},
		}
	case "spells":
		title = "Casting Spells"
		playerSetup = &match.ScriptedOpening{
			Hand: []string{uidCrimsonHam, uidSpiralGate, uidBrawlerZyler, uidAquaHulcus, uidBraidClaw},
			Mana: []string{uidCrimsonHam, uidSpiralGate, uidAquaHulcus},
		}
		botSetup = &match.ScriptedOpening{
			Battlezone: []string{uidBraidClaw, uidLaUraGiga},
		}
	case "blockers":
		title = "Blockers & Defense"
		pDeck = lightDeck.Cards
		playerSetup = &match.ScriptedOpening{
			Hand:       []string{uidEmeraldGrass, uidLaUraGiga, uidHolyAwe, uidBrawlerZyler, uidAquaHulcus},
			Mana:       []string{uidLaUraGiga, uidEmeraldGrass, uidHolyAwe},
			Battlezone: []string{uidLaUraGiga},
		}
		botSetup = &match.ScriptedOpening{
			Mana:       []string{uidBraidClaw, uidCrimsonHam},
			Battlezone: []string{uidBrawlerZyler},
		}
	case "shield-triggers":
		title = "Shield Triggers"
		playerSetup = &match.ScriptedOpening{
			Hand:    []string{uidBrawlerZyler, uidCrimsonHam, uidAquaHulcus, uidBraidClaw, uidMightyShout},
			Shields: []string{uidTerrorPit, uidHolyAwe, uidSpiralGate, uidCrimsonHam, uidBrawlerZyler},
			Mana:    []string{uidBrawlerZyler, uidCrimsonHam, uidAquaHulcus},
		}
		botSetup = &match.ScriptedOpening{
			Mana:       []string{uidBraidClaw, uidCrimsonHam, uidBronzeArm},
			Battlezone: []string{uidBrawlerZyler},
		}
	case "evolution":
		title = "Evolution Creatures"
		pDeck = natureDeck.Cards
		playerSetup = &match.ScriptedOpening{
			Hand:       []string{uidBarkwhip, uidBronzeArm, uidMightyShout, uidBurningMane, uidCrimsonHam},
			Mana:       []string{uidBronzeArm, uidMightyShout, uidBurningMane},
			Battlezone: []string{uidBronzeArm},
		}
	case "multicolor":
		title = "Multicolor & Civilizations"
		pDeck = multiDeck.Cards
		playerSetup = &match.ScriptedOpening{
			Hand: []string{uidTajimal, uidEstol, uidSpiralGate, uidLaUraGiga, uidHolyAwe},
			Mana: []string{uidLaUraGiga, uidAquaHulcus, uidEmeraldGrass},
		}
	case "puzzle-scenarios":
		title = "Challenge Puzzles"
		pDeck = natureDeck.Cards
		playerSetup = &match.ScriptedOpening{
			Hand:       []string{uidBarkwhip, uidCrimsonHam, uidBrawlerZyler, uidMightyShout, uidSpiralGate},
			Shields:    []string{uidHolyAwe},
			Mana:       []string{uidBronzeArm, uidMightyShout, uidCrimsonHam, uidSpiralGate},
			Battlezone: []string{uidBronzeArm, uidBrawlerZyler},
		}
		botSetup = &match.ScriptedOpening{
			Shields:    []string{uidLaUraGiga, uidEmeraldGrass},
			Mana:       []string{uidLaUraGiga, uidEmeraldGrass, uidBraidClaw},
			Battlezone: []string{uidLaUraGiga},
		}
	case "practice-duel":
		title = "Practice Match vs Beginner Bot"
		botName = "Duel Bot (Beginner)"
	default:
		write(w, http.StatusBadRequest, Json{"message": "Unknown interactive tutorial lesson"})
		return
	}

	humanUID := "tut-human-" + randomID()
	botUID := "tut-bot-" + randomID()
	m := api.matchSystem.NewMatch(
		"Tutorial: "+title,
		humanUID,
		username,
		pDeck,
		botUID,
		botName,
		bDeck,
		false,
		false,
		match.FormatDescriptor{ID: "tutorial", Name: title},
		humanUID,
	)
	m.EnableArenaRules()
	m.SetTutorialMode(true)
	if lessonID != "practice-duel" {
		m.SetSkipOpening(true)
	}
	m.SetBotConfig(450, 750, 0)
	m.Seats[0].Avatar = avatar
	m.Seats[2].Avatar = "duel-bot"
	m.Seats[2].IsBot = true
	m.Seats[2].BotDifficulty = botDiff
	m.Seats[2].DeckName = botDeck.Name
	if playerSetup != nil {
		m.SetScriptedOpening(1, *playerSetup)
	}
	if botSetup != nil {
		m.SetScriptedOpening(2, *botSetup)
	}
	m.InitializeBots()

	duelToken, err := signDuelToken(m.ID, humanUID, username, avatar)
	if err != nil {
		m.Dispose()
		write(w, http.StatusInternalServerError, Json{"message": "Could not prepare tutorial session"})
		return
	}

	write(w, http.StatusCreated, startTutorialResponse{
		MatchID:   m.ID,
		DuelToken: duelToken,
		LessonID:  lessonID,
		Title:     title,
		Username:  username,
		Avatar:    avatar,
	})
}
