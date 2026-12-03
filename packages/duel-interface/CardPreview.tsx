import { cardImageUrl } from "./cardImages";
import { useEffect } from "react";
import { Button } from "./Button";

export interface CardPreviewPowerStats {
  hasPower?: boolean;
  basePower?: number;
  currentPower?: number;
  attackingPower?: number;
}

interface CardPreviewProps {
  visible: boolean;
  imageId: string | null;
  name: string | null;
  powerStats?: CardPreviewPowerStats | null;
  onClose: () => void;
}

export function CardPreview({
  visible,
  imageId,
  name,
  powerStats,
  onClose,
}: CardPreviewProps) {
  useEffect(() => {
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === "Escape" && visible) {
        onClose();
      }
    };

    if (visible) {
      document.addEventListener("keydown", handleEscape);
      document.body.style.overflow = "hidden";
    }

    return () => {
      document.removeEventListener("keydown", handleEscape);
      document.body.style.overflow = "";
    };
  }, [visible, onClose]);

  const handleOverlayClick = (e: React.MouseEvent) => {
    if (e.target === e.currentTarget) {
      onClose();
    }
  };

  if (!visible) return null;

  const imageUrl = imageId ? cardImageUrl(imageId) : "";
  const showPowerBox =
    Boolean(powerStats?.hasPower) && powerStats?.currentPower !== undefined;
  const currentPower = powerStats?.currentPower ?? 0;
  const basePower = powerStats?.basePower ?? currentPower;
  const attackingPower = powerStats?.attackingPower ?? currentPower;
  const delta = currentPower - basePower;

  return (
    <div
      className="fixed inset-0 bg-black/65 flex items-center justify-center p-4"
      style={{ zIndex: 1100 }}
      onClick={handleOverlayClick}
    >
      <div className="flex flex-col items-center gap-3 max-w-[92vw]">
        <img
          src={imageUrl}
          alt={name || "Card preview"}
          className="shadow-2xl"
          style={{
            maxHeight: showPowerBox ? "70vh" : "80vh",
            maxWidth: "90vw",
            height: "auto",
            width: "auto",
            borderRadius: "5%",
          }}
        />
        {showPowerBox && (
          <div className="dm-preview-power" role="status">
            <div>
              <span>Base Power</span>
              <strong>{basePower.toLocaleString()}</strong>
            </div>
            <div>
              <span>Current Power</span>
              <strong
                className={
                  delta > 0
                    ? "text-cyan-300"
                    : delta < 0
                      ? "text-rose-300"
                      : "text-white"
                }
              >
                {currentPower.toLocaleString()}
                {delta !== 0
                  ? ` (${delta > 0 ? "+" : ""}${delta.toLocaleString()})`
                  : ""}
              </strong>
            </div>
            {attackingPower !== currentPower && (
              <div>
                <span>When Attacking</span>
                <strong className="text-amber-300">
                  {attackingPower.toLocaleString()}
                </strong>
              </div>
            )}
          </div>
        )}
        <Button variant="gray" onClick={onClose}>
          Close Preview
        </Button>
      </div>
    </div>
  );
}
