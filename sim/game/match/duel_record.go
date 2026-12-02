package match

type DuelRecordPlayer struct {
	UID      string
	Username string
	Deck     string
}

type DuelRecord struct {
	UID             string
	Players         [4]DuelRecordPlayer
	Started         int64
	Ended           int64
	Turns           int
	Winner          string
	WonByDisconnect bool
}
