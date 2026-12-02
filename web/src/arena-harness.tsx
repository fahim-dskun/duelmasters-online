import "./index.css";
import { createRoot } from "react-dom/client";
import { Duel } from "../../packages/duel-interface";
createRoot(document.getElementById("root")!).render(<Duel hostUrl="ws://fixture.invalid" duelId="test" duelToken="test" />);
