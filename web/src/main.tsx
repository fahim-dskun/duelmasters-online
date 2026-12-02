import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";
import { setCardImageBase } from "../../packages/duel-interface";

setCardImageBase(import.meta.env.VITE_CARD_IMAGE_BASE);

createRoot(document.getElementById("root")!).render(<App />);
