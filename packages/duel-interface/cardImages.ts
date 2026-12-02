let base = "https://scans.shobu.io";

// The production entry point may select a locally supplied, licensed collection.
export function setCardImageBase(value?: string): void {
  base = (value || "https://scans.shobu.io").replace(/\/+$/, "");
}

export function cardImageUrl(id: string): string {
  return `${base}/${encodeURIComponent(id || "backside")}.jpg`;
}
