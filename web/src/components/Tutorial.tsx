import { useCallback, useState } from "react";
import {
  Duel,
  playTutorialCompleteSound,
  playTutorialLessonCompleteSound,
  playTutorialStepSound,
  playUiClickSound,
  type BattleEffect,
  type DuelFinishedMessage,
  type MatchState,
} from "../../../packages/duel-interface";
import { api, errorMessage } from "../api";
import type { TutorialLessonProgress } from "../types";

export interface TutorialLessonDef {
  id: string;
  number: number;
  title: string;
  summary: string;
  mode: "interactive-guide" | "live-engine";
  steps: {
    prompt: string;
    hint: string;
    highlightZone?: string;
    check?: (state: MatchState, effects: BattleEffect[]) => boolean;
  }[];
  quizQuestion?: {
    prompt: string;
    options: string[];
    correctIndex: number;
    explanation: string;
  };
}

export const TUTORIAL_LESSONS: readonly TutorialLessonDef[] = [
  {
    id: "zones-overview",
    number: 1,
    title: "Board Layout & Zones",
    summary: "Learn every zone of the Duel Masters battlefield: Hand, Mana, Shields, Battlezone, Graveyard, and Deck.",
    mode: "interactive-guide",
    steps: [
      {
        prompt: "Each player starts with 5 face-down Shields protecting them and 5 cards in Hand.",
        hint: "A player wins by breaking all 5 opponent shields and landing one final direct attack!",
      },
      {
        prompt: "Your Mana Zone sits at the bottom. Every card in Duel Masters can be placed face-up into Mana!",
        hint: "Tapped cards rotate 90° and untap at the start of your next turn.",
      },
      {
        prompt: "Check understanding before advancing:",
        hint: "Answer the quick check below to complete Lesson 1.",
      },
    ],
    quizQuestion: {
      prompt: "How many Shields does a duelist begin a match with?",
      options: ["3 Shields", "5 Shields", "7 Shields"],
      correctIndex: 1,
      explanation: "Players begin each duel with 5 Shields and draw 5 cards.",
    },
  },
  {
    id: "card-anatomy",
    number: 2,
    title: "Reading Cards & Turn Phases",
    summary: "Understand Mana Cost, Civilization Icons, Creature Power, Spells vs Creatures, and Turn Phases.",
    mode: "interactive-guide",
    steps: [
      {
        prompt: "Top-left number = Mana Cost. Bottom-left number = Creature Power in battle!",
        hint: "To summon a creature or cast a spell, tap total mana equal to its cost, including at least one mana matching each required civilization.",
      },
      {
        prompt: "Turn Order: Untap → Start of Turn → Draw (skipped by first player Turn 1!) → Charge Mana → Main/Attack → End.",
        hint: "You can only charge ONE card into Mana per turn, BEFORE casting spells or attacking.",
      },
    ],
    quizQuestion: {
      prompt: "Who skips the Draw Step on the very first turn of a 1v1 game?",
      options: ["Both players", "The player going first", "The player going second"],
      correctIndex: 1,
      explanation: "In Duel Masters 1v1 rules, the starting player skips drawing on Turn 1.",
    },
  },
  {
    id: "mana-charging",
    number: 3,
    title: "Mana Charging & Turn Flow",
    summary: "Enter a live Duel vs Academy Bot to practice charging Mana during Charge Step and passing the turn.",
    mode: "live-engine",
    steps: [
      {
        prompt: "Drag ANY card from your Hand down into your Mana Zone (or select it and click Add to Mana).",
        hint: "Every card in Duel Masters can serve as mana! Charging once per turn fuels bigger plays.",
        highlightZone: "myManazone",
        check: (st) => st.me.manazone.length >= 1 || st.hasAddedManaThisRound,
      },
      {
        prompt: "Great! Now press End Turn on the right control panel to pass to Academy Instructor Bot.",
        hint: "After you play or attack you can no longer charge mana that turn.",
        check: (st) => !st.myTurn && st.me.manazone.length >= 1,
      },
    ],
  },
  {
    id: "summoning-attacking",
    number: 4,
    title: "Summoning Creatures & Attacking",
    summary: "Pay Mana to summon a creature, wait out summoning sickness, and break an opponent's Shield!",
    mode: "live-engine",
    steps: [
      {
        prompt: "Summon Brawler Zyler (Cost 2) or Deadly Fighter Braid Claw (Cost 1) from your Hand into Your Field!",
        hint: "Cards glowing with a bright border have enough matching mana available to play.",
        highlightZone: "myPlayzone",
        check: (st) => st.me.playzone.length >= 1,
      },
      {
        prompt: "Pass turns or attack next turn until one of your creatures breaks at least one enemy Shield!",
        hint: "Newly summoned non-Speed Attacker creatures wait 1 turn for summoning sickness before attacking.",
        highlightZone: "opponentShieldzone",
        check: (st, fx) =>
          st.opponent.shieldzone.length < 5 || fx.some((e) => e.kind === "shield_break"),
      },
    ],
  },
  {
    id: "spells",
    number: 5,
    title: "Casting Spells",
    summary: "Use Crimson Hammer or Spiral Gate from your hand to disrupt the bot's Battlezone.",
    mode: "live-engine",
    steps: [
      {
        prompt: "Play Crimson Hammer or Spiral Gate from your Hand onto Your Field to destroy or bounce an enemy creature!",
        hint: "Spells go straight to the Graveyard after resolving their effect.",
        highlightZone: "hand",
        check: (st, fx) =>
          st.me.graveyard.length >= 1 || fx.some((e) => e.kind === "spell"),
      },
    ],
  },
  {
    id: "blockers",
    number: 6,
    title: "Blockers & Defense",
    summary: "End your turn with an untapped Blocker (La Ura Giga / Emerald Grass) and defend against the bot's attack!",
    mode: "live-engine",
    steps: [
      {
        prompt: "Notice your Blocker creature on your field — press End Turn without tapping it so it can guard!",
        hint: "Tapped creatures CANNOT block during the opponent's turn!",
        highlightZone: "myPlayzone",
        check: (st) => !st.myTurn && st.me.playzone.some((c) => (c.flags & 1) === 0),
      },
      {
        prompt: "When the Bot attacks you, click Confirm / select your Blocker in the reaction popup!",
        hint: "Blockers intercept incoming attacks toward your shields or tapped creatures.",
        check: (_st, fx) => fx.some((e) => e.kind === "attack_blocked"),
      },
    ],
  },
  {
    id: "shield-triggers",
    number: 7,
    title: "Shield Triggers",
    summary: "Experience free defensive comebacks when an opponent breaks a Shield with the Shield Trigger symbol!",
    mode: "live-engine",
    steps: [
      {
        prompt: "Pass turn so the Bot attacks your Shields — your shields are stocked with Shield Triggers!",
        hint: "When a Shield Trigger card is broken from shields, you may cast/summon it for FREE immediately!",
        highlightZone: "myShieldzone",
        check: (_st, fx) =>
          fx.some((e) => e.kind === "shield_break" || e.kind === "spell" || e.kind === "summon"),
      },
    ],
  },
  {
    id: "evolution",
    number: 8,
    title: "Evolution Creatures",
    summary: "Evolve Bronze-Arm Tribe into Barkwhip, the Smasher and swing immediately with no summoning sickness!",
    mode: "live-engine",
    steps: [
      {
        prompt: "Charge Nature mana if needed, then play Barkwhip, the Smasher (Cost 2) onto your Beast Folk in play!",
        hint: "Evolution creatures stack on top of a matching race and can attack the SAME turn they enter play!",
        highlightZone: "myPlayzone",
        check: (st) =>
          st.me.playzone.some((c) => c.name.toLowerCase().includes("barkwhip")),
      },
    ],
  },
  {
    id: "multicolor",
    number: 9,
    title: "Multicolor & Civilizations",
    summary: "Practice charging dual-civilization cards (enters Mana tapped!) and satisfying multiciv mana costs.",
    mode: "live-engine",
    steps: [
      {
        prompt: "Charge Tajimal, Vizier of Aqua into Mana Zone — notice dual-civ cards enter Mana TAPPED!",
        hint: "Once untapped next turn, a Light/Water mana card can satisfy either Light OR Water requirements.",
        highlightZone: "myManazone",
        check: (st) => st.me.manazone.length >= 4,
      },
      {
        prompt: "Cast a Light/Water card or summon Estol once both civilizations are unlocked!",
        hint: "You must tap at least 1 Light mana AND at least 1 Water mana for Light/Water cards.",
        check: (st) => st.me.playzone.length >= 1,
      },
    ],
  },
  {
    id: "puzzle-scenarios",
    number: 10,
    title: "Challenge Puzzles (Lethal Sequence)",
    summary: "Put it all together: evolve Barkwhip, clear the Light Blocker, and win in one clean sequence!",
    mode: "live-engine",
    steps: [
      {
        prompt: "Puzzle Goal: Evolve Barkwhip / use Spiral Gate or Crimson Hammer to bypass the blocker and break through!",
        hint: "Try evolving Bronze-Arm Tribe → Barkwhip (boosts all Beast Folk!), or bounce Emerald Grass with Spiral Gate!",
        check: (st, fx) =>
          st.opponent.shieldzone.length < 2 || fx.some((e) => e.kind === "shield_break"),
      },
    ],
  },
  {
    id: "formats-2v2",
    number: 11,
    title: "1v1 vs 2v2 Team Rules",
    summary: "Understand 2v2 Partner Play: Shared Turn Rotation (A1 → B1 → A2 → B2), Target Selection, and Elimination.",
    mode: "interactive-guide",
    steps: [
      {
        prompt: "Turn Rotation alternates teams cleanly: Team A Seat 1 → Team B Seat 1 → Team A Seat 2 → Team B Seat 2.",
        hint: "Every duelist still owns their own Deck, 5 Shields, Hand, and Mana Zone — they are NEVER pooled!",
      },
      {
        prompt: "Only a team whose BOTH players lose (0 shields + direct attack or deck-out) loses the match!",
        hint: "You can switch enemy board tabs in 2v2 matches to target the opponent with fewer shields.",
      },
    ],
    quizQuestion: {
      prompt: "In 2v2 Team Combat, what is shared between teammates?",
      options: [
        "Teammates share one combined 10-shield pool",
        "Teammates share team victory/defeat and alternating turn rotation, while each keeps their own zones",
        "Teammates can spend each other's Mana Zone directly",
      ],
      correctIndex: 1,
      explanation: "Each duelist has their own independent Hand, Mana, Field, Shields, and Deck; teams win or lose together!",
    },
  },
  {
    id: "practice-duel",
    number: 12,
    title: "Practice Match vs Beginner Bot",
    summary: "Apply everything you've learned in a full unranked Duel Masters match against Duel Bot (Beginner)!",
    mode: "live-engine",
    steps: [
      {
        prompt: "Play out the full duel against Duel Bot (Beginner) with Unlimited turn timer and no decision auto-timeouts!",
        hint: "Win OR finish a full duel to earn your Academy Graduate badge!",
        check: () => false,
      },
    ],
  },
];

interface TutorialProps {
  username: string;
  avatar: string;
  progress: Record<string, TutorialLessonProgress>;
  onMarkLessonComplete: (lessonId: string) => Promise<void> | void;
  onClose: () => void;
}

function resolveWsHostUrl(): string {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}`;
}

export function Tutorial({
  username,
  avatar,
  progress,
  onMarkLessonComplete,
  onClose,
}: TutorialProps) {
  const [activeLessonId, setActiveLessonId] = useState<string | null>(null);
  const [guideStepIdx, setGuideStepIdx] = useState(0);
  const [quizChoice, setQuizChoice] = useState<number | null>(null);
  const [quizFeedback, setQuizFeedback] = useState("");
  const [liveSession, setLiveSession] = useState<{
    lesson: TutorialLessonDef;
    matchId: string;
    duelToken: string;
  } | null>(null);
  const [liveStepIdx, setLiveStepIdx] = useState(0);
  const [recentEffects, setRecentEffects] = useState<BattleEffect[]>([]);
  const [hudCollapsed, setHudCollapsed] = useState(false);
  const [lessonCompletedBanner, setLessonCompletedBanner] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const completedCount = TUTORIAL_LESSONS.filter((l) => progress[l.id]?.completed).length;

  const markDone = useCallback(
    async (lesson: TutorialLessonDef) => {
      await onMarkLessonComplete(lesson.id);
      if (completedCount + 1 >= TUTORIAL_LESSONS.length) {
        playTutorialCompleteSound();
      } else {
        playTutorialLessonCompleteSound();
      }
      setLessonCompletedBanner(`Lesson ${lesson.number} Complete: ${lesson.title}!`);
    },
    [onMarkLessonComplete, completedCount],
  );

  const launchLesson = async (lesson: TutorialLessonDef) => {
    setError("");
    setLessonCompletedBanner(null);
    playUiClickSound();

    if (lesson.mode === "interactive-guide") {
      setLiveSession(null);
      setActiveLessonId(lesson.id);
      setGuideStepIdx(0);
      setQuizChoice(null);
      setQuizFeedback("");
      return;
    }

    setBusy(true);
    try {
      const res = await api.startTutorial({
        lessonId: lesson.id,
        username,
        avatar,
      });
      setActiveLessonId(lesson.id);
      setLiveStepIdx(0);
      setRecentEffects([]);
      setLiveSession({
        lesson,
        matchId: res.matchId,
        duelToken: res.duelToken,
      });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const handleBattleEvent = useCallback((eff: BattleEffect) => {
    setRecentEffects((prev) => [...prev.slice(-19), eff]);
  }, []);

  const handleLiveState = useCallback(
    (state: MatchState) => {
      if (!liveSession) return;
      const lesson = liveSession.lesson;
      const step = lesson.steps[liveStepIdx];
      if (!step?.check) return;
      if (step.check(state, recentEffects)) {
        if (liveStepIdx + 1 < lesson.steps.length) {
          playTutorialStepSound();
          setLiveStepIdx((i) => i + 1);
        } else {
          void markDone(lesson);
        }
      }
    },
    [liveSession, liveStepIdx, recentEffects, markDone],
  );

  const handleLiveFinished = useCallback(
    (_msg: DuelFinishedMessage) => {
      if (liveSession) {
        void markDone(liveSession.lesson);
      }
      setLiveSession(null);
    },
    [liveSession, markDone],
  );

  // Fullscreen live tutorial wrapper around real Duel arena
  if (liveSession) {
    const activeStep = liveSession.lesson.steps[liveStepIdx] ?? liveSession.lesson.steps[0];
    const highlightZone = activeStep?.highlightZone;
    return (
      <div className="relative h-[100dvh] w-full overflow-hidden">
        {highlightZone && (
          <style>{`[data-dm-zone="${highlightZone}"] { box-shadow: 0 0 0 2px #e5bd65, 0 0 18px rgba(229,189,101,0.45) !important; border-radius: 8px; }`}</style>
        )}
        <Duel
          hostUrl={resolveWsHostUrl()}
          duelId={liveSession.matchId}
          duelToken={liveSession.duelToken}
          onStateChange={handleLiveState}
          onBattleEvent={handleBattleEvent}
          onLeaveDuel={() => setLiveSession(null)}
          onDuelFinished={handleLiveFinished}
        />

        <div className="pointer-events-auto fixed bottom-4 left-4 z-40 max-w-sm rounded-xl border border-[#e5bd65]/50 bg-[#0b1322]/95 p-3.5 text-xs text-[#e2e8f0] shadow-2xl backdrop-blur">
          <div className="flex items-center justify-between gap-2">
            <span className="font-bold text-[#f2d282]">
              Academy · Lesson {liveSession.lesson.number}: {liveSession.lesson.title}
            </span>
            <div className="flex gap-1">
              <button
                type="button"
                onClick={() => setHudCollapsed((c) => !c)}
                className="rounded border border-[#24364d] px-1.5 py-0.5 text-[10px] text-[#94a3b8] hover:text-white"
              >
                {hudCollapsed ? "Expand" : "Minimize"}
              </button>
              <button
                type="button"
                onClick={() => setLiveSession(null)}
                className="rounded border border-red-400/35 px-1.5 py-0.5 text-[10px] text-red-200 hover:bg-red-950/50"
              >
                Exit
              </button>
            </div>
          </div>

          {!hudCollapsed && (
            <div className="mt-2 space-y-2">
              {lessonCompletedBanner && (
                <div className="rounded border border-emerald-400/45 bg-emerald-950/60 px-2.5 py-1.5 font-semibold text-emerald-200">
                  {lessonCompletedBanner} Keep playing or exit anytime!
                </div>
              )}
              <div className="text-[11px] font-medium text-[#38d5ff]">
                Step {liveStepIdx + 1} of {liveSession.lesson.steps.length}
              </div>
              <p className="text-xs font-medium text-white">{activeStep?.prompt}</p>
              <p className="text-[11px] text-[#94a3b8]">{activeStep?.hint}</p>
              <div className="flex items-center justify-between pt-1 text-[10px] text-[#64748b]">
                <span>Unlimited Turn Timer · Guided Mode</span>
                <button
                  type="button"
                  onClick={() => {
                    const nextIdx = TUTORIAL_LESSONS.findIndex((l) => l.id === liveSession.lesson.id) + 1;
                    if (nextIdx < TUTORIAL_LESSONS.length) {
                      void launchLesson(TUTORIAL_LESSONS[nextIdx]);
                    } else {
                      setLiveSession(null);
                    }
                  }}
                  className="text-[#e5bd65] hover:underline"
                >
                  Next Lesson →
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    );
  }

  const activeGuide = TUTORIAL_LESSONS.find((l) => l.id === activeLessonId && l.mode === "interactive-guide");

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm">
      <div className="flex max-h-[92vh] w-full max-w-5xl flex-col overflow-hidden rounded-xl border border-[#24364d] bg-[#0d1525] text-[#e2e8f0] shadow-2xl">
        <div className="flex items-center justify-between border-b border-[#24364d] px-5 py-4">
          <div>
            <h2 className="text-lg font-bold text-[#f2d282]">Duel Masters Academy (Tutorial Mode)</h2>
            <p className="text-xs text-[#94a3b8]">
              {completedCount}/{TUTORIAL_LESSONS.length} lessons completed · Learn at your own pace with unlimited timers.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close tutorial"
            className="rounded-lg border border-[#24364d] px-2.5 py-1 text-xs text-[#94a3b8] hover:text-white"
          >
            ✕
          </button>
        </div>

        <div className="h-1.5 w-full bg-[#070d18]">
          <div
            className="h-full bg-gradient-to-r from-[#38d5ff] to-[#e5bd65] transition-all duration-300"
            style={{ width: `${Math.round((completedCount / TUTORIAL_LESSONS.length) * 100)}%` }}
          />
        </div>

        {error && (
          <div className="mx-5 mt-3 rounded-lg border border-red-500/40 bg-red-950/50 px-3 py-2 text-xs text-red-200">
            {error}
          </div>
        )}

        <div className="min-h-0 flex-1 overflow-y-auto p-5">
          {activeGuide ? (
            <div className="mx-auto max-w-2xl space-y-4">
              <button
                type="button"
                onClick={() => setActiveLessonId(null)}
                className="text-xs text-[#38d5ff] hover:underline"
              >
                ← Back to All 12 Lessons
              </button>
              <div className="rounded-xl border border-[#24364d] bg-[#070d18] p-5">
                <div className="text-xs font-semibold text-[#38d5ff]">
                  Lesson {activeGuide.number} of 12
                </div>
                <h3 className="mt-1 text-xl font-bold text-[#f2d282]">{activeGuide.title}</h3>
                <p className="mt-1 text-xs text-[#94a3b8]">{activeGuide.summary}</p>

                <div className="mt-5 space-y-3">
                  {activeGuide.steps.map((s, idx) => (
                    <div
                      key={idx}
                      className={`rounded-lg border p-3 ${
                        idx <= guideStepIdx
                          ? "border-[#e5bd65]/40 bg-[#101c31]"
                          : "border-[#24364d]/50 bg-[#070d18]/40 opacity-50"
                      }`}
                    >
                      <div className="text-xs font-semibold text-white">{s.prompt}</div>
                      <div className="mt-1 text-xs text-[#94a3b8]">{s.hint}</div>
                    </div>
                  ))}
                </div>

                {guideStepIdx < activeGuide.steps.length - 1 ? (
                  <button
                    type="button"
                    onClick={() => {
                      playTutorialStepSound();
                      setGuideStepIdx((i) => i + 1);
                    }}
                    className="mt-4 rounded-lg bg-[#e5bd65] px-4 py-2 text-xs font-bold text-[#08101c]"
                  >
                    Next Concept →
                  </button>
                ) : activeGuide.quizQuestion ? (
                  <div className="mt-5 rounded-lg border border-[#38d5ff]/35 bg-[#0b1526] p-4">
                    <div className="text-xs font-bold text-[#38d5ff]">Knowledge Check</div>
                    <p className="mt-1 text-sm font-medium text-white">{activeGuide.quizQuestion.prompt}</p>
                    <div className="mt-3 space-y-2">
                      {activeGuide.quizQuestion.options.map((opt, idx) => (
                        <button
                          key={idx}
                          type="button"
                          onClick={() => {
                            setQuizChoice(idx);
                            if (idx === activeGuide.quizQuestion!.correctIndex) {
                              setQuizFeedback(`Correct! ${activeGuide.quizQuestion!.explanation}`);
                              void markDone(activeGuide);
                            } else {
                              setQuizFeedback("Not quite — re-read the concept cards above and try again!");
                            }
                          }}
                          className={`w-full rounded-lg border px-3 py-2 text-left text-xs transition ${
                            quizChoice === idx
                              ? idx === activeGuide.quizQuestion!.correctIndex
                                ? "border-emerald-400 bg-emerald-950/50 text-emerald-100"
                                : "border-red-400 bg-red-950/50 text-red-100"
                              : "border-[#24364d] bg-[#070d18] text-[#cbd5e1] hover:border-white/30"
                          }`}
                        >
                          {opt}
                        </button>
                      ))}
                    </div>
                    {quizFeedback && <p className="mt-2.5 text-xs text-[#f2d282]">{quizFeedback}</p>}
                  </div>
                ) : null}
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {TUTORIAL_LESSONS.map((lesson) => {
                const done = Boolean(progress[lesson.id]?.completed);
                return (
                  <div
                    key={lesson.id}
                    className={`flex flex-col justify-between rounded-xl border p-4 transition ${
                      done
                        ? "border-emerald-500/40 bg-emerald-950/15"
                        : "border-[#24364d] bg-[#070d18]/90 hover:border-[#38d5ff]/40"
                    }`}
                  >
                    <div>
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-[11px] font-bold uppercase tracking-wider text-[#38d5ff]">
                          Lesson {lesson.number} · {lesson.mode === "live-engine" ? "Live Board" : "Guide"}
                        </span>
                        {done && (
                          <span className="rounded bg-emerald-500/20 px-1.5 py-0.5 text-[10px] font-bold text-emerald-300">
                            ✓ Completed
                          </span>
                        )}
                      </div>
                      <h3 className="mt-1.5 font-bold text-white">{lesson.title}</h3>
                      <p className="mt-1 text-xs leading-relaxed text-[#94a3b8]">{lesson.summary}</p>
                    </div>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => launchLesson(lesson)}
                      className="mt-3 w-full rounded-lg border border-[#e5bd65]/40 bg-[#e5bd65]/10 py-1.5 text-xs font-bold text-[#f2d282] hover:bg-[#e5bd65]/20 disabled:opacity-50"
                    >
                      {busy ? "Launching..." : done ? "Replay Lesson" : "Start Lesson"}
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
