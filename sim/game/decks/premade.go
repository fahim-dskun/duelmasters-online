package decks

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
)

type DeckStatus string

const (
	StatusOfficial DeckStatus = "official"
	StatusAdapted  DeckStatus = "adapted"
	StatusCustom   DeckStatus = "custom"
)

type CardEntry struct {
	UID   string `json:"uid"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type PremadeDeck struct {
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	Civilizations   []string    `json:"civilizations"`
	Description     string      `json:"description"`
	Difficulty      string      `json:"difficulty"`
	Playstyle       string      `json:"playstyle"`
	Status          DeckStatus  `json:"status"`
	SourceURL       string      `json:"sourceUrl,omitempty"`
	AdaptationNotes string      `json:"adaptationNotes,omitempty"`
	FeaturedCards   []string    `json:"featuredCards"`
	Entries         []CardEntry `json:"entries"`
	Cards           []string    `json:"cards"`
}

func expandEntries(entries []CardEntry) []string {
	total := 0
	for _, e := range entries {
		total += e.Count
	}
	cards := make([]string, 0, total)
	for _, e := range entries {
		for i := 0; i < e.Count; i++ {
			cards = append(cards, e.UID)
		}
	}
	return cards
}

func cloneDeckTemplate(d PremadeDeck) PremadeDeck {
	cp := d
	cp.Civilizations = append([]string(nil), d.Civilizations...)
	cp.FeaturedCards = append([]string(nil), d.FeaturedCards...)
	cp.Entries = append([]CardEntry(nil), d.Entries...)
	cp.Cards = append([]string(nil), d.Cards...)
	return cp
}

var premadeCatalog []PremadeDeck
var premadeByID map[string]PremadeDeck

func init() {
	raw := []PremadeDeck{
		{
			ID:            "shobus-fire",
			Name:          "Shobu's Fire Deck",
			Civilizations: []string{"Fire"},
			Description:   "Shobu Kirifuda's classic DM-02 Fire rush deck featuring fast Human attackers, Armored Cannon Balbaro evolutions, and burn removal.",
			Difficulty:    "beginner",
			Playstyle:     "Aggressive Rush",
			Status:        StatusOfficial,
			SourceURL:     "https://duelmasters.fandom.com/wiki/Shobu%27s_Fire_Deck",
			FeaturedCards: []string{"24353d06-89ef-4867-9513-485750d01e10", "cf536a4d-1512-44d8-b0e6-615d0725e3f0", "48c5c29b-2f4e-4a57-86b4-864c6f0dc124"},
			Entries: []CardEntry{
				{UID: "cf536a4d-1512-44d8-b0e6-615d0725e3f0", Name: "Metalwing Skyterror", Count: 1},
				{UID: "35a9315c-2c08-46e0-b96b-daf3e8e996ce", Name: "Magma Gazer", Count: 1},
				{UID: "9311b3ec-fe9e-45bd-a989-dc00aec3ca60", Name: "Dogarn, the Marauder", Count: 1},
				{UID: "6cf85053-abaa-4577-b151-86123004980e", Name: "Draglide", Count: 1},
				{UID: "a8503655-fdcb-48e2-bfb0-0ad3aae31f0e", Name: "Rothus, the Traveler", Count: 1},
				{UID: "5cafc789-e730-4472-9a62-8b333b2691e6", Name: "Burning Power", Count: 1},
				{UID: "41c0664d-1969-487d-bde5-866127c1c49e", Name: "Stonesaur", Count: 1},
				{UID: "48c5c29b-2f4e-4a57-86b4-864c6f0dc124", Name: "Tornado Flame", Count: 2},
				{UID: "24353d06-89ef-4867-9513-485750d01e10", Name: "Armored Cannon Balbaro", Count: 2},
				{UID: "becd0856-fb8b-46fd-a950-b57cc5d17c70", Name: "Super Explosive Volcanodon", Count: 2},
				{UID: "d067285f-10ea-4666-99c8-bc23e27e3262", Name: "Meteosaur", Count: 2},
				{UID: "87a102b5-71fd-410a-a8f0-c35182217f08", Name: "Crimson Hammer", Count: 2},
				{UID: "ba8c4d25-a352-4725-a3aa-6eb015f99d6c", Name: "Galsaur", Count: 2},
				{UID: "ae66061e-6039-4dee-abf0-51169913bb35", Name: "Armored Walker Urherion", Count: 3},
				{UID: "af3bc221-1cc2-4f58-83ea-2673ac2c66c5", Name: "Immortal Baron, Vorg", Count: 3},
				{UID: "5370bad9-1260-455e-8120-ea89badc7eaf", Name: "Brawler Zyler", Count: 3},
				{UID: "9fed2257-362f-43c7-b50e-5526ccf799aa", Name: "Mini Titan Gett", Count: 4},
				{UID: "ebd730e1-1099-41ec-a028-6ef1d4cf91b2", Name: "Fatal Attacker Horvath", Count: 4},
				{UID: "c5a869f4-a959-4667-a352-92df5369e0b9", Name: "Deadly Fighter Braid Claw", Count: 4},
			},
		},
		{
			ID:            "kokujos-darkness",
			Name:          "Kokujo's Darkness Deck",
			Civilizations: []string{"Darkness"},
			Description:   "Kokujo's DM-02 Darkness deck combining Parasite Worm evolutions, hand disruption, blockers, and classic removal.",
			Difficulty:    "beginner",
			Playstyle:     "Disruption & Control",
			Status:        StatusOfficial,
			SourceURL:     "https://duelmasters.fandom.com/wiki/Kokujo%27s_Darkness_Deck",
			FeaturedCards: []string{"66ee3b9e-fdbf-41c2-9363-5327572706f2", "5883180e-d88c-4f24-b17c-f5a837420147", "839f780b-067b-4b3c-9090-7cd614375da9"},
			Entries: []CardEntry{
				{UID: "839f780b-067b-4b3c-9090-7cd614375da9", Name: "Amber Piercer", Count: 1},
				{UID: "f3ded71d-3cf9-415b-a9d2-b759ca0ce07b", Name: "Bloody Squito", Count: 3},
				{UID: "cc9762c3-515a-4734-a3fe-1e0c4c3b3d71", Name: "Bone Assassin, the Ripper", Count: 2},
				{UID: "4d3201e8-0d9b-481e-b8e3-86cb90058e20", Name: "Bone Spider", Count: 2},
				{UID: "66ee3b9e-fdbf-41c2-9363-5327572706f2", Name: "Chaos Worm", Count: 2},
				{UID: "162f70fb-33f7-4436-a114-41f255c0ce7e", Name: "Dark Raven, Shadow of Grief", Count: 1},
				{UID: "6f2cc530-1228-4b03-9ec0-ba24f6a367bf", Name: "Dark Reversal", Count: 1},
				{UID: "d1703c3b-8e49-4959-8322-ae11a7ca6632", Name: "Death Smoke", Count: 3},
				{UID: "fcf2f484-c471-4a5d-bc41-1fcd56604d73", Name: "General Dark Fiend", Count: 1},
				{UID: "ae797f95-54b1-48e9-9216-f315b39826bd", Name: "Ghost Touch", Count: 3},
				{UID: "5d73062e-acff-47e6-b49a-c0bb1a1762b5", Name: "Gigagiele", Count: 1},
				{UID: "84b7a5f2-cbfc-4d2d-a757-6685aa38c241", Name: "Gray Balloon, Shadow of Greed", Count: 1},
				{UID: "733a4f35-7470-40e3-9cd7-479aa965bfbb", Name: "Horrid Worm", Count: 4},
				{UID: "4916f651-6169-4e8b-be5d-6a3237dc0a70", Name: "Marrow Ooze, the Twister", Count: 2},
				{UID: "ea878730-fde0-4bd0-ad25-95e49f54a1b2", Name: "Masked Horror, Shadow of Scorn", Count: 1},
				{UID: "ec3213d2-6914-4091-bf86-869354a36b15", Name: "Poison Worm", Count: 1},
				{UID: "ec46daa1-49ce-4b88-b2bc-e923672ad0f3", Name: "Skeleton Soldier, the Defiled", Count: 2},
				{UID: "a7eceb07-4f6d-4b2b-8dba-7a3df8f803f7", Name: "Stinger Worm", Count: 1},
				{UID: "edd6cffc-8c91-4682-b8af-64cfe823103b", Name: "Swamp Worm", Count: 3},
				{UID: "5883180e-d88c-4f24-b17c-f5a837420147", Name: "Terror Pit", Count: 1},
				{UID: "90b2ed59-828c-4237-ac2e-b7008a02ad2e", Name: "Wandering Braineater", Count: 1},
				{UID: "e2b992ee-91a3-49d3-8228-7be60a0b9ec5", Name: "Writhing Bone Ghoul", Count: 3},
			},
		},
		{
			ID:            "rise-of-the-dragonoids",
			Name:          "Rise of the Dragonoids",
			Civilizations: []string{"Fire"},
			Description:   "DM-08 Fire theme deck built around Cocco Lupia dragon cost reduction, Speed Attackers, and heavy Dragonoids.",
			Difficulty:    "intermediate",
			Playstyle:     "Dragon Tempo",
			Status:        StatusOfficial,
			SourceURL:     "https://duelmasters.fandom.com/wiki/Rise_of_the_Dragonoids_Deck",
			FeaturedCards: []string{"8b7fc29b-d79c-4b08-a88e-9d055d02c6e8", "6ed6f9e5-65b8-45b6-9792-b6b5428dac42", "fa4fc042-7238-495d-9706-2d7b733bcff7"},
			Entries: []CardEntry{
				{UID: "6ed6f9e5-65b8-45b6-9792-b6b5428dac42", Name: "Bruiser Dragon", Count: 3},
				{UID: "8b7fc29b-d79c-4b08-a88e-9d055d02c6e8", Name: "Cocco Lupia", Count: 3},
				{UID: "76da3804-df25-4773-ba2f-ea17bab89f2d", Name: "Comet Missile", Count: 2},
				{UID: "c5a869f4-a959-4667-a352-92df5369e0b9", Name: "Deadly Fighter Braid Claw", Count: 3},
				{UID: "507077aa-7b0b-42c8-a38e-7ff28846c159", Name: "Energy Charger", Count: 1},
				{UID: "c782edd9-34ef-47f5-8f16-af2c3b107a36", Name: "Fire Sweeper Burning Hellion", Count: 2},
				{UID: "006d63ab-f038-455d-ae0b-254778f51813", Name: "Furious Onslaught", Count: 2},
				{UID: "fa4fc042-7238-495d-9706-2d7b733bcff7", Name: "Gazarias Dragon", Count: 4},
				{UID: "d8ac2ab1-2d02-4877-9d79-35e0e003e8fa", Name: "Kyrstron, Lair Delver", Count: 2},
				{UID: "8112be9d-50a9-4489-b3f8-257aeed62205", Name: "Magmadragon Melgars", Count: 4},
				{UID: "3d6b7853-c3eb-446c-aee1-984ed00b04ac", Name: "Phantom Dragon's Flame", Count: 2},
				{UID: "708d2e3a-76dd-40d6-9278-345383b3047a", Name: "Pyrofighter Magnus", Count: 2},
				{UID: "becd0856-fb8b-46fd-a950-b57cc5d17c70", Name: "Super Explosive Volcanodon", Count: 1},
				{UID: "08a6f16d-36bc-48a9-a704-122875759618", Name: "Torchclencher", Count: 3},
				{UID: "48c5c29b-2f4e-4a57-86b4-864c6f0dc124", Name: "Tornado Flame", Count: 2},
				{UID: "2cf1ccb5-50d8-4a50-902e-85a8ee0a5a04", Name: "Totto Pipicchi", Count: 3},
				{UID: "d031c833-da73-42a0-af4a-cd2a8ce9af6d", Name: "Volcano Charger", Count: 1},
			},
		},
		{
			ID:            "disruptive-forces",
			Name:          "Disruptive Forces",
			Civilizations: []string{"Darkness", "Fire"},
			Description:   "DM-06 Darkness/Fire theme deck combining hand disruption and destruction spells with aggressive Speed Attackers.",
			Difficulty:    "intermediate",
			Playstyle:     "Aggro Control",
			Status:        StatusOfficial,
			SourceURL:     "https://duelmasters.fandom.com/wiki/Disruptive_Forces_Deck",
			FeaturedCards: []string{"47b35edf-3982-48af-b98b-5548300de386", "65df0a97-9686-4a93-a586-28b491592806", "ba955ab0-5bb3-4aaf-82f3-293522e65a9c"},
			Entries: []CardEntry{
				{UID: "452aead9-2a65-46b1-84b2-383fe99ddc5f", Name: "Creeping Plague", Count: 1},
				{UID: "d1703c3b-8e49-4959-8322-ae11a7ca6632", Name: "Death Smoke", Count: 2},
				{UID: "ae797f95-54b1-48e9-9216-f315b39826bd", Name: "Ghost Touch", Count: 2},
				{UID: "8805e361-8971-4251-9bd5-a1f044be4185", Name: "Grinning Axe, the Monstrosity", Count: 2},
				{UID: "733a4f35-7470-40e3-9cd7-479aa965bfbb", Name: "Horrid Worm", Count: 2},
				{UID: "d5a09c99-985e-412e-b77f-558c059db7ee", Name: "Jewel Spider", Count: 2},
				{UID: "ba955ab0-5bb3-4aaf-82f3-293522e65a9c", Name: "Locomotiver", Count: 2},
				{UID: "5006e5ef-2b00-434e-94ae-9d992d0df5c1", Name: "Lone Tear, Shadow of Solitude", Count: 1},
				{UID: "42ee6087-94cf-45cc-9e0b-baf73a008d81", Name: "Lupa, Poison-Tipped Doll", Count: 2},
				{UID: "b2a80ade-8d00-4aa7-ad89-30473dfecd1b", Name: "Proclamation of Death", Count: 2},
				{UID: "8e3510d7-fe27-4e62-91b7-b6c869a615e3", Name: "Scheming Hands", Count: 2},
				{UID: "47b35edf-3982-48af-b98b-5548300de386", Name: "Schuka, Duke of Amnesia", Count: 1},
				{UID: "f773e1f2-37d0-45c2-a34f-63e91094aab1", Name: "Snake Attack", Count: 1},
				{UID: "65df0a97-9686-4a93-a586-28b491592806", Name: "Armored Decimator Valkaizer", Count: 1},
				{UID: "dac08511-6c9a-44cf-b328-237acb678305", Name: "Bombat, General of Speed", Count: 2},
				{UID: "e1e112d7-11e1-4f01-9c91-00a2b1626043", Name: "Bombersaur", Count: 1},
				{UID: "1674d51c-378d-4257-b2b7-e587d1edbdd8", Name: "Choya, the Unheeding", Count: 1},
				{UID: "5c424a0f-5bbd-41cd-9279-2b408f7e5935", Name: "Crisis Boulder", Count: 1},
				{UID: "0277a21a-7456-48f0-84b1-fbe7f5010196", Name: "Cutthroat Skyterror", Count: 1},
				{UID: "0bea1262-311a-47b1-888d-dd065cfe3d7f", Name: "Engineer Kipo", Count: 2},
				{UID: "0f5a2f7e-74df-4ae5-ab0e-300b1761b417", Name: "Explosive Dude Joe", Count: 1},
				{UID: "5e73baca-4680-4c67-aa52-e4da9ac44e15", Name: "Legionnaire Lizard", Count: 1},
				{UID: "791d2be3-e30d-4215-8db7-aaccda3dc890", Name: "Migasa, Adept of Chaos", Count: 1},
				{UID: "3d6b7853-c3eb-446c-aee1-984ed00b04ac", Name: "Phantom Dragon's Flame", Count: 1},
				{UID: "708d2e3a-76dd-40d6-9278-345383b3047a", Name: "Pyrofighter Magnus", Count: 2},
				{UID: "ab743952-7857-490a-b6d6-6ecd9f0d68c8", Name: "Rikabu, the Dismantler", Count: 3},
			},
		},
		{
			ID:            "hard-silence",
			Name:          "Hard Silence",
			Civilizations: []string{"Light", "Water", "Darkness"},
			Description:   "DM-10 theme deck built around Silent Skill creatures, multicivilization synergy, and defensive tempo.",
			Difficulty:    "intermediate",
			Playstyle:     "Silent Skill & Tempo",
			Status:        StatusOfficial,
			SourceURL:     "https://duelmasters.fandom.com/wiki/Hard_Silence_Deck",
			FeaturedCards: []string{"45b61aee-5393-4268-ad4b-a678c18b1584", "868dd8dd-7777-4bc2-94d4-7d7ccaf8f999", "a8e806e4-9675-49c1-b4c1-4c9ab2fa789d"},
			Entries: []CardEntry{
				{UID: "1a2317fa-3710-418e-9b99-a3489f34285a", Name: "Kejila, the Hidden Horror", Count: 1},
				{UID: "ef6d1314-1005-4b5d-9afe-827ffe3ba58a", Name: "Aqua Skydiver", Count: 1},
				{UID: "45b61aee-5393-4268-ad4b-a678c18b1584", Name: "Mystic Magician", Count: 1},
				{UID: "a8e806e4-9675-49c1-b4c1-4c9ab2fa789d", Name: "Pala Olesis, Morning Guardian", Count: 1},
				{UID: "868dd8dd-7777-4bc2-94d4-7d7ccaf8f999", Name: "Soderlight, the Cold Blade", Count: 1},
				{UID: "6f2cc530-1228-4b03-9ec0-ba24f6a367bf", Name: "Dark Reversal", Count: 2},
				{UID: "7b30a97f-ff81-40bc-b7c5-9532a2e1ae85", Name: "Estol, Vizier of Aqua", Count: 2},
				{UID: "e7b18dba-e6e6-426a-9e57-c4b1088d79d6", Name: "Gigamente", Count: 1},
				{UID: "d5d57060-ca58-48e1-8903-9b8362c92b0d", Name: "Ruby Grass", Count: 2},
				{UID: "10e8af32-72f0-486c-abdc-dd1088735cb7", Name: "Submarine Project", Count: 1},
				{UID: "1136d769-2ddf-4e56-ab54-6ed02e270452", Name: "Tajimal, Vizier of Aqua", Count: 3},
				{UID: "750f39b7-c3d3-4fd4-bf07-a45712195c42", Name: "Venom Worm", Count: 1},
				{UID: "a15ddc75-f015-42b6-be15-eb17e1da2779", Name: "Battery Cluster", Count: 4},
				{UID: "d2e9e450-11c3-430c-9e1a-364f3232110b", Name: "Cosmic Wing", Count: 2},
				{UID: "8e45b9c2-9845-4cdc-88f7-2c062364ce5a", Name: "Fluorogill Manta", Count: 2},
				{UID: "afeecd61-4c89-4ab9-9c25-297551fe3624", Name: "Kaemira, the Oracle", Count: 2},
				{UID: "476c377a-f91b-4c04-93ee-8c0c2ef27c5f", Name: "Flohdani, the Spydroid", Count: 3},
				{UID: "06e93dfb-b8d7-4307-a444-a3eba52ad63c", Name: "Hourglass Mutant", Count: 2},
				{UID: "cf96ecd5-481a-4a63-b8f1-61731525d956", Name: "Kelp Candle", Count: 3},
				{UID: "460fc2eb-c7cd-42d5-9bed-a98de4f59026", Name: "Milporo", Count: 3},
				{UID: "be80f0e8-05b7-4914-916a-f24d5e616ea8", Name: "Spiral Gate", Count: 2},
			},
		},
		{
			ID:              "twin-swarm",
			Name:            "Twin Swarm (Adapted)",
			Civilizations:   []string{"Fire", "Nature"},
			Description:     "Fire/Nature swarm deck combining Beast Folk mana ramp and Barkwhip evolution with fast Fire Humans.",
			Difficulty:      "beginner",
			Playstyle:       "Beatdown & Ramp",
			Status:          StatusAdapted,
			SourceURL:       "https://duelmasters.fandom.com/wiki/Twin_Swarm_Deck",
			AdaptationNotes: "Completed the remaining 6 slots from the partial Twin Swarm reference list with 2x Crimson Hammer, 2x Deadly Fighter Braid Claw, and 2x Mighty Shouter.",
			FeaturedCards:   []string{"48ab3f2b-4ae3-41a4-ae6f-61b49c958bdb", "015fd6bb-37a9-45cf-bb6b-a5497412b880", "2690a6cc-9919-4a76-8bf6-69d4602e0047"},
			Entries: []CardEntry{
				{UID: "d2bb3950-66b9-4af0-9160-4946c17c143a", Name: "Armored Raider Gandaval", Count: 2},
				{UID: "bf2605e3-3b96-48ee-a73c-74f15ee8fed5", Name: "Brad, Super Kickin' Dynamo", Count: 3},
				{UID: "5370bad9-1260-455e-8120-ea89badc7eaf", Name: "Brawler Zyler", Count: 2},
				{UID: "3c1ea573-d8d1-44db-8fc8-8703e5b84bc0", Name: "Mezger, Commando Leader", Count: 2},
				{UID: "447deba1-788b-4cbc-bd73-b4e48e2b848b", Name: "Supersonic Jet Pack", Count: 2},
				{UID: "48c5c29b-2f4e-4a57-86b4-864c6f0dc124", Name: "Tornado Flame", Count: 2},
				{UID: "3bc35246-4632-4eae-b656-fa5eea34b033", Name: "Adventure Boar", Count: 4},
				{UID: "48ab3f2b-4ae3-41a4-ae6f-61b49c958bdb", Name: "Barkwhip, the Smasher", Count: 2},
				{UID: "015fd6bb-37a9-45cf-bb6b-a5497412b880", Name: "Bronze-Arm Tribe", Count: 3},
				{UID: "1d72eb3e-5185-449a-a16f-391bd2338343", Name: "Burning Mane", Count: 3},
				{UID: "ea7ebbe2-59ce-4257-a5b6-8b074c4ed75d", Name: "Cavern Raider", Count: 3},
				{UID: "2690a6cc-9919-4a76-8bf6-69d4602e0047", Name: "Earth Ripper, Talon of Rage", Count: 1},
				{UID: "6dfdd98c-da99-4a5d-9595-51430026d97d", Name: "Faerie Life", Count: 3},
				{UID: "b8e18b9a-5ba1-40c1-bcee-78f5e3e194fe", Name: "Silvermoon Trailblazer", Count: 2},
				{UID: "87a102b5-71fd-410a-a8f0-c35182217f08", Name: "Crimson Hammer", Count: 2},
				{UID: "c5a869f4-a959-4667-a352-92df5369e0b9", Name: "Deadly Fighter Braid Claw", Count: 2},
				{UID: "0e26fe1a-a9d1-4c78-80e9-7f4cc0e4c1c8", Name: "Mighty Shouter", Count: 2},
			},
		},
		{
			ID:            "tidal-tactician",
			Name:          "Tidal Tactician",
			Civilizations: []string{"Water"},
			Description:   "Custom beginner-friendly mono-Water deck emphasizing card draw, bounce tempo, unblockable attackers, and Crystal Lancer.",
			Difficulty:    "beginner",
			Playstyle:     "Draw & Bounce Tempo",
			Status:        StatusCustom,
			FeaturedCards: []string{"57eeb3c3-2561-4841-a381-2e50d17533d1", "3f0fb8f6-d01e-4005-8340-b84584f50a2a", "ecd61b34-85ca-4a91-b993-7a8c9976a2b5"},
			Entries: []CardEntry{
				{UID: "a31acf59-bf6a-4e52-9158-53103e5e9951", Name: "Aqua Guard", Count: 4},
				{UID: "9781089f-1aa9-4a75-b106-35e9d431e31d", Name: "Aqua Vehicle", Count: 4},
				{UID: "d96cdbba-0e60-4d8e-9394-4830b11f559d", Name: "Emeral", Count: 2},
				{UID: "57eeb3c3-2561-4841-a381-2e50d17533d1", Name: "Aqua Hulcus", Count: 4},
				{UID: "596f5b72-2502-4120-81f9-9ff9a17271d8", Name: "Candy Drop", Count: 3},
				{UID: "be80f0e8-05b7-4914-916a-f24d5e616ea8", Name: "Spiral Gate", Count: 4},
				{UID: "b7f236fd-e7eb-41cc-912a-5239c134f265", Name: "Energy Stream", Count: 3},
				{UID: "7f225860-af37-47ac-9b36-1480872576b6", Name: "Brain Serum", Count: 3},
				{UID: "09b218fc-9c5a-48ef-9555-4908932271e9", Name: "Aqua Knight", Count: 3},
				{UID: "ecd61b34-85ca-4a91-b993-7a8c9976a2b5", Name: "Corile", Count: 3},
				{UID: "3f0fb8f6-d01e-4005-8340-b84584f50a2a", Name: "Crystal Lancer", Count: 3},
				{UID: "f5b9c2d5-970d-4578-a521-acccd856cfdf", Name: "Aqua Surfer", Count: 2},
				{UID: "a3331db6-d3c2-4b3f-9fcc-f4aa9fc2bb52", Name: "Teleportation", Count: 2},
			},
		},
		{
			ID:            "solar-sentinel",
			Name:          "Solar Sentinel",
			Civilizations: []string{"Light"},
			Description:   "Custom beginner-friendly mono-Light fortress with efficient blockers, tap control, Holy Awe shield triggers, and Angel Command finishers.",
			Difficulty:    "beginner",
			Playstyle:     "Defense & Tap Control",
			Status:        StatusCustom,
			FeaturedCards: []string{"c05fe45d-690e-4856-bddb-5f46154e57e5", "0ec572b0-ffaf-4abd-a540-ba26c98aacc5", "5d3d7052-e5fa-4502-8d31-c72673232317"},
			Entries: []CardEntry{
				{UID: "c05fe45d-690e-4856-bddb-5f46154e57e5", Name: "La Ura Giga, Sky Guardian", Count: 4},
				{UID: "ecd1ae69-4f63-4e8d-a3f4-9a5c81f98a20", Name: "Emerald Grass", Count: 4},
				{UID: "7b58e8c2-0b1e-4ef5-812f-e667c2092c73", Name: "Reusol, the Oracle", Count: 3},
				{UID: "9430e127-ce64-4572-b386-f1ce3f50e94a", Name: "Solar Ray", Count: 3},
				{UID: "725a28b7-8c06-4691-93d8-1c6b0dacdba5", Name: "Senatine Jade Tree", Count: 4},
				{UID: "616c146e-049f-4720-a225-0a189729ca79", Name: "Chilias, the Oracle", Count: 3},
				{UID: "749d1209-4847-4401-8d70-8c95fd26c220", Name: "Magris, Vizier of Magnetism", Count: 3},
				{UID: "0993f972-634e-4175-86a5-25074a5bd165", Name: "Kolon, the Oracle", Count: 3},
				{UID: "6a909066-2011-4de7-9a97-cab333dca4cf", Name: "Mist Rias, Sonic Guardian", Count: 3},
				{UID: "eccceb7c-834c-4bf9-b0cd-c2dc6fad3dbf", Name: "Szubs Kin, Twilight Guardian", Count: 2},
				{UID: "0ec572b0-ffaf-4abd-a540-ba26c98aacc5", Name: "Holy Awe", Count: 4},
				{UID: "25a2af16-cc42-4f4c-8c3d-59fb3a7ca74b", Name: "Urth, Purifying Elemental", Count: 2},
				{UID: "5d3d7052-e5fa-4502-8d31-c72673232317", Name: "Hanusa, Radiance Elemental", Count: 2},
			},
		},
		{
			ID:            "verdant-ramp",
			Name:          "Verdant Ramp",
			Civilizations: []string{"Nature"},
			Description:   "Custom beginner-friendly mono-Nature deck accelerating mana with Faerie Life and Bronze-Arm Tribe into heavy Double Breakers.",
			Difficulty:    "beginner",
			Playstyle:     "Mana Ramp & Big Beasts",
			Status:        StatusCustom,
			FeaturedCards: []string{"015fd6bb-37a9-45cf-bb6b-a5497412b880", "6dfdd98c-da99-4a5d-9595-51430026d97d", "48ab3f2b-4ae3-41a4-ae6f-61b49c958bdb"},
			Entries: []CardEntry{
				{UID: "1d72eb3e-5185-449a-a16f-391bd2338343", Name: "Burning Mane", Count: 4},
				{UID: "10e0e90f-ad7d-4b69-98d5-f01525eb1cdd", Name: "Steel Smasher", Count: 4},
				{UID: "6dfdd98c-da99-4a5d-9595-51430026d97d", Name: "Faerie Life", Count: 4},
				{UID: "48ab3f2b-4ae3-41a4-ae6f-61b49c958bdb", Name: "Barkwhip, the Smasher", Count: 3},
				{UID: "015fd6bb-37a9-45cf-bb6b-a5497412b880", Name: "Bronze-Arm Tribe", Count: 4},
				{UID: "fcd0cb50-b687-4180-90a8-390aeb8705cc", Name: "Fear Fang", Count: 3},
				{UID: "0e26fe1a-a9d1-4c78-80e9-7f4cc0e4c1c8", Name: "Mighty Shouter", Count: 3},
				{UID: "32acfe8b-90fc-4ba9-b6ad-7655c0abee12", Name: "Dimension Gate", Count: 3},
				{UID: "5170634d-1574-4a06-b3bd-3c546fb9191e", Name: "Mana Nexus", Count: 2},
				{UID: "2aeae452-5630-4f86-b073-7e9dc07adc43", Name: "Stampeding Longhorn", Count: 3},
				{UID: "6e381955-231b-4e4e-a14b-82509a5e193b", Name: "Rumbling Terahorn", Count: 2},
				{UID: "a2e11f7f-63f4-4357-9e77-5314576dff45", Name: "Natural Snare", Count: 3},
				{UID: "c761c174-87c3-4f4a-ab94-aa837c5ab587", Name: "Tower Shell", Count: 2},
			},
		},
		{
			ID:            "hydro-shadow-control",
			Name:          "Hydro-Shadow Control",
			Civilizations: []string{"Water", "Darkness"},
			Description:   "Custom intermediate Water/Darkness control list pairing card draw and bounce with discard and hard creature removal.",
			Difficulty:    "intermediate",
			Playstyle:     "Control & Hand Disruption",
			Status:        StatusCustom,
			FeaturedCards: []string{"ecd61b34-85ca-4a91-b993-7a8c9976a2b5", "5883180e-d88c-4f24-b17c-f5a837420147", "dbdbad44-6a62-4eff-b8f1-95f56588a13a"},
			Entries: []CardEntry{
				{UID: "a31acf59-bf6a-4e52-9158-53103e5e9951", Name: "Aqua Guard", Count: 3},
				{UID: "d96cdbba-0e60-4d8e-9394-4830b11f559d", Name: "Emeral", Count: 2},
				{UID: "be80f0e8-05b7-4914-916a-f24d5e616ea8", Name: "Spiral Gate", Count: 3},
				{UID: "57eeb3c3-2561-4841-a381-2e50d17533d1", Name: "Aqua Hulcus", Count: 4},
				{UID: "b7f236fd-e7eb-41cc-912a-5239c134f265", Name: "Energy Stream", Count: 3},
				{UID: "ecd61b34-85ca-4a91-b993-7a8c9976a2b5", Name: "Corile", Count: 3},
				{UID: "f5b9c2d5-970d-4578-a521-acccd856cfdf", Name: "Aqua Surfer", Count: 2},
				{UID: "f3ded71d-3cf9-415b-a9d2-b759ca0ce07b", Name: "Bloody Squito", Count: 3},
				{UID: "ae797f95-54b1-48e9-9216-f315b39826bd", Name: "Ghost Touch", Count: 3},
				{UID: "733a4f35-7470-40e3-9cd7-479aa965bfbb", Name: "Horrid Worm", Count: 3},
				{UID: "d1703c3b-8e49-4959-8322-ae11a7ca6632", Name: "Death Smoke", Count: 3},
				{UID: "f9810ff9-ae5e-41c5-a88d-4bf6324e1c7e", Name: "Cranium Clamp", Count: 2},
				{UID: "5883180e-d88c-4f24-b17c-f5a837420147", Name: "Terror Pit", Count: 3},
				{UID: "fae765a5-fa73-4627-94d1-f74f2ed00792", Name: "Lost Soul", Count: 1},
				{UID: "dbdbad44-6a62-4eff-b8f1-95f56588a13a", Name: "Vampire Silphy", Count: 2},
			},
		},
		{
			ID:            "radiant-grove",
			Name:          "Radiant Grove",
			Civilizations: []string{"Light", "Nature"},
			Description:   "Custom intermediate Light/Nature deck ramping into defensive walls, card-advantage engines, and powerful shield-trigger comebacks.",
			Difficulty:    "intermediate",
			Playstyle:     "Midrange Ramp & Defense",
			Status:        StatusCustom,
			FeaturedCards: []string{"6a909066-2011-4de7-9a97-cab333dca4cf", "0ec572b0-ffaf-4abd-a540-ba26c98aacc5", "015fd6bb-37a9-45cf-bb6b-a5497412b880"},
			Entries: []CardEntry{
				{UID: "c05fe45d-690e-4856-bddb-5f46154e57e5", Name: "La Ura Giga, Sky Guardian", Count: 3},
				{UID: "ecd1ae69-4f63-4e8d-a3f4-9a5c81f98a20", Name: "Emerald Grass", Count: 3},
				{UID: "725a28b7-8c06-4691-93d8-1c6b0dacdba5", Name: "Senatine Jade Tree", Count: 3},
				{UID: "749d1209-4847-4401-8d70-8c95fd26c220", Name: "Magris, Vizier of Magnetism", Count: 3},
				{UID: "6a909066-2011-4de7-9a97-cab333dca4cf", Name: "Mist Rias, Sonic Guardian", Count: 3},
				{UID: "0ec572b0-ffaf-4abd-a540-ba26c98aacc5", Name: "Holy Awe", Count: 4},
				{UID: "25a2af16-cc42-4f4c-8c3d-59fb3a7ca74b", Name: "Urth, Purifying Elemental", Count: 2},
				{UID: "6dfdd98c-da99-4a5d-9595-51430026d97d", Name: "Faerie Life", Count: 4},
				{UID: "1d72eb3e-5185-449a-a16f-391bd2338343", Name: "Burning Mane", Count: 3},
				{UID: "015fd6bb-37a9-45cf-bb6b-a5497412b880", Name: "Bronze-Arm Tribe", Count: 4},
				{UID: "32acfe8b-90fc-4ba9-b6ad-7655c0abee12", Name: "Dimension Gate", Count: 2},
				{UID: "48ab3f2b-4ae3-41a4-ae6f-61b49c958bdb", Name: "Barkwhip, the Smasher", Count: 3},
				{UID: "a2e11f7f-63f4-4357-9e77-5314576dff45", Name: "Natural Snare", Count: 3},
			},
		},
	}

	premadeByID = make(map[string]PremadeDeck, len(raw))
	premadeCatalog = make([]PremadeDeck, 0, len(raw))
	for _, d := range raw {
		d.Cards = expandEntries(d.Entries)
		premadeCatalog = append(premadeCatalog, d)
		premadeByID[d.ID] = d
	}
}

// ListPremadeDecks returns fresh copies of all pre-made deck templates.
func ListPremadeDecks() []PremadeDeck {
	out := make([]PremadeDeck, len(premadeCatalog))
	for i, d := range premadeCatalog {
		out[i] = cloneDeckTemplate(d)
	}
	return out
}

// GetPremadeDeck looks up a template by ID and returns an independent copy.
func GetPremadeDeck(id string) (PremadeDeck, bool) {
	d, ok := premadeByID[strings.TrimSpace(id)]
	if !ok {
		return PremadeDeck{}, false
	}
	return cloneDeckTemplate(d), true
}

// RandomPremadeDeckForDifficulty selects a compatible pre-made deck for a bot.
func RandomPremadeDeckForDifficulty(difficulty string, rng *rand.Rand) PremadeDeck {
	diff := strings.ToLower(strings.TrimSpace(difficulty))
	candidates := make([]PremadeDeck, 0, len(premadeCatalog))
	for _, d := range premadeCatalog {
		if diff == "beginner" && d.Difficulty != "beginner" {
			continue
		}
		candidates = append(candidates, d)
	}
	if len(candidates) == 0 {
		candidates = premadeCatalog
	}
	idx := 0
	if rng != nil {
		idx = rng.Intn(len(candidates))
	} else {
		idx = rand.Intn(len(candidates))
	}
	return cloneDeckTemplate(candidates[idx])
}

// ValidatePremadeDeck checks structural validity without importing match.
func ValidateDeckEntries(cards []string, knownCard func(uid string) bool) error {
	if len(cards) != 40 {
		return fmt.Errorf("a deck must contain exactly 40 cards (got %d)", len(cards))
	}
	counts := make(map[string]int, 40)
	for _, raw := range cards {
		uid := strings.TrimSpace(raw)
		if uid == "" {
			return fmt.Errorf("deck contains an empty card uid")
		}
		if knownCard != nil && !knownCard(uid) {
			return fmt.Errorf("unknown card uid %q", uid)
		}
		counts[uid]++
		if counts[uid] > 4 {
			return fmt.Errorf("card %q exceeds 4 copies", uid)
		}
	}
	return nil
}

// SummarizeEntries converts a flat 40-card slice into sorted CardEntry counts.
func SummarizeEntries(cards []string, nameLookup func(uid string) string) []CardEntry {
	counts := make(map[string]int)
	for _, c := range cards {
		counts[c]++
	}
	uids := make([]string, 0, len(counts))
	for uid := range counts {
		uids = append(uids, uid)
	}
	sort.Strings(uids)
	out := make([]CardEntry, 0, len(uids))
	for _, uid := range uids {
		name := uid
		if nameLookup != nil {
			if n := nameLookup(uid); n != "" {
				name = n
			}
		}
		out = append(out, CardEntry{UID: uid, Name: name, Count: counts[uid]})
	}
	return out
}
