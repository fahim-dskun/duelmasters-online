import { cardImageUrl } from "./cardImages";
import { useEffect, useRef, useState } from "react";
import type { Civilization } from "./battleEffects";

export interface CardProps {
  virtualId?: string;
  name?: string;
  imageId?: string;
  rotated?: boolean;
  flipped?: boolean;
  /** Small index drawn in the card's top right corner, used to number shields. */
  number?: number;
  showPower?: boolean;
  hasPower?: boolean;
  basePower?: number;
  currentPower?: number;
  attackingPower?: number;
  interactable?: boolean;
  canAddToBattlezone?: boolean;
  canAddToManazone?: boolean;
  hasTapAbility?: boolean;
  selected?: boolean;
  summonEffect?: boolean;
  summonCivs?: Civilization[];
  manaEffect?: boolean;
  manaCivs?: Civilization[];
  combatRole?: "attacker" | "defender" | "blocker" | null;
  inHand?: boolean;
  onAddToBattlezone?: (virtualId: string) => void;
  onAddToManazone?: (virtualId: string) => void;
  onTapAbility?: (virtualId: string) => void;
  isDragging?: boolean;
  draggable?: boolean;
  onDragStart?: (e: React.PointerEvent) => void;
  onRightClick?: () => void;
}

export function Card({
  virtualId,
  name,
  imageId,
  rotated = false,
  flipped = false,
  number,
  showPower = false,
  hasPower = false,
  basePower,
  currentPower,
  attackingPower,
  interactable = false,
  selected = false,
  summonEffect = false,
  summonCivs,
  manaEffect = false,
  manaCivs,
  combatRole = null,
  inHand = false,
  canAddToBattlezone = true,
  canAddToManazone = true,
  hasTapAbility = false,
  onAddToBattlezone,
  onAddToManazone,
  onTapAbility,
  isDragging = false,
  draggable = false,
  onDragStart,
  onRightClick,
}: CardProps) {
  const imgRef = useRef<HTMLImageElement>(null);
  const [horizontalMargin, setHorizontalMargin] = useState("2rem");

  useEffect(() => {
    const updateMargin = () => {
      if (imgRef.current && rotated) {
        const height = imgRef.current.offsetHeight;
        // Calculate margin proportional to card height
        // Use smaller margins for smaller cards, larger for bigger cards
        const margin = Math.max(12, Math.min(32, height * 0.15));
        setHorizontalMargin(`${margin}px`);
      }
    };

    updateMargin();
    window.addEventListener("resize", updateMargin);
    return () => window.removeEventListener("resize", updateMargin);
  }, [rotated]);

  // Pointer events give one stream for mouse, touch and pen. Binding mouse and
  // touch separately made a tap fire both paths, because the browser follows a
  // touch with compatibility mouse events, and the second path immediately
  // undid the selection the first one made.
  const handlePointerDown = (e: React.PointerEvent) => {
    if (!draggable || !onDragStart) {
      return;
    }

    // Only the mouse needs its default suppressed, to stop a press from
    // starting a native image drag or a text selection. Doing the same for
    // touch would take the gesture away from the browser before it has had a
    // chance to decide whether the finger is scrolling the row.
    if (e.pointerType === "mouse") {
      e.preventDefault();
    }

    onDragStart(e);
  };

  const handleContextMenu = (e: React.MouseEvent) => {
    e.preventDefault();
    if (onRightClick) {
      onRightClick();
    }
  };

  const activeCivs: (Civilization | "default")[] =
    summonCivs && summonCivs.length > 0 ? summonCivs : ["default"];
  const activeManaCivs: (Civilization | "default")[] =
    manaCivs && manaCivs.length > 0 ? manaCivs : ["default"];

  const cardClasses = [
    "group relative flex-shrink-0 h-full dm-card",
    inHand ? "dm-card-in-hand" : "",
    interactable && inHand && canAddToBattlezone ? "dm-card-playable" : "",
    interactable && !inHand && hasTapAbility && !rotated ? "dm-card-tap-ready" : "",
    summonEffect ? "dm-card-summon" : "",
    summonEffect && activeCivs[0] !== "default" ? `dm-civ-${activeCivs[0]}` : "",
    manaEffect ? "dm-card-mana" : "",
    manaEffect && activeManaCivs[0] !== "default" ? `dm-civ-${activeManaCivs[0]}` : "",
    combatRole === "attacker" ? "dm-card-combat-attacker" : "",
    combatRole === "defender" ? "dm-card-combat-defender" : "",
    combatRole === "blocker" ? "dm-card-blocker-flash" : "",
    selected ? "dm-card-selected" : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <>
      <div className={cardClasses}>
        {/* Card image */}
        <img
          ref={imgRef}
          src={cardImageUrl(imageId || "backside")}
          alt={name || "Backside card"}
          draggable={false}
          className={`block h-full w-auto flex-shrink-0 ${
            interactable && !isDragging ? "cursor-grab" : ""
          } ${
            rotated && flipped
              ? "-rotate-90"
              : rotated
                ? "rotate-90"
                : flipped
                  ? "rotate-180"
                  : ""
          } ${isDragging ? "opacity-0" : ""} ${
            selected ? "ring-1 ring-blue-100" : ""
          }`}
          onPointerDown={handlePointerDown}
          onContextMenu={handleContextMenu}
          onClick={() => { if (!draggable) onRightClick?.(); }}
          style={{
            // Rows scroll sideways while every drop target sits above or below
            // them, so the two gestures split cleanly by direction: the browser
            // keeps horizontal panning, and a drag has to start vertically.
            // Without this a finger landing on one of your own cards could
            // never scroll the row, because the card owned the whole gesture.
            // When the browser claims the pan it fires pointercancel, which the
            // board listens for to drop the half-started drag.
            touchAction: draggable ? "pan-x" : "auto",
            borderRadius: "5%",
            marginLeft: rotated ? horizontalMargin : undefined,
            marginRight: rotated ? horizontalMargin : undefined,
          }}
        />

        {summonEffect && (
          <span className="dm-card-vfx" aria-hidden="true">
            {activeCivs.map((civ) => (
              <span key={civ} className={`dm-vfx-layer dm-vfx-${civ}`}>
                <i /><i /><i /><i /><i /><i />
              </span>
            ))}
          </span>
        )}

        {manaEffect && (
          <span className="dm-card-mana-vfx" aria-hidden="true">
            {activeManaCivs.map((civ) => (
              <span key={civ} className={`dm-mana-layer dm-vfx-${civ}`}>
                <i /><i /><i /><i /><i /><i />
              </span>
            ))}
          </span>
        )}

        {combatRole === "defender" && (
          <span className="dm-card-clash" aria-hidden="true">
            <span className="dm-slash dm-slash-a" />
            <span className="dm-slash dm-slash-b" />
            <span className="dm-clash-core" />
          </span>
        )}

        {combatRole === "blocker" && (
          <span className="dm-card-barrier" aria-hidden="true">
            <span className="dm-barrier-shield" />
            <span className="dm-barrier-ring" />
          </span>
        )}

        {/* Kept upright and in the same screen corner even when the card is
            flipped, so a shield's number stays readable from either side. */}
        {number !== undefined && (
          <span className="pointer-events-none absolute top-[2%] right-[10%] text-[clamp(0.55rem,1.1vh,0.8rem)] leading-none text-white drop-shadow-[0_1px_2px_rgba(0,0,0,0.9)]">
            {number}
          </span>
        )}

        {showPower &&
          hasPower &&
          currentPower !== undefined &&
          !flipped && (() => {
            const delta = basePower !== undefined ? currentPower - basePower : 0;
            const hasAttackBonus =
              attackingPower !== undefined && attackingPower !== currentPower;
            const stateClass =
              delta > 0
                ? "dm-power-buff"
                : delta < 0
                  ? "dm-power-debuff"
                  : "";
            const titleParts = [
              `Power: ${currentPower.toLocaleString()}`,
              basePower !== undefined && delta !== 0
                ? `Base: ${basePower.toLocaleString()}`
                : "",
              hasAttackBonus && attackingPower !== undefined
                ? `When Attacking: ${attackingPower.toLocaleString()}`
                : "",
            ].filter(Boolean);
            return (
              <span
                className={`dm-power-badge ${stateClass} ${hasAttackBonus ? "dm-power-has-atk" : ""}`}
                title={titleParts.join(" · ")}
              >
                {currentPower}
                {hasAttackBonus ? "⚔" : ""}
              </span>
            );
          })()}
      </div>
    </>
  );
}
