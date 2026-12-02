import { useCallback, useEffect, useState } from "react";
import { Home } from "./components/Home";
import { Room } from "./components/Room";

type Route = { name: "home" } | { name: "room"; roomId: string };

function parseRoute(): Route {
  const path = window.location.pathname.replace(/\/+$/, "");
  const room = /^\/room\/([^/]+)$/.exec(path);
  if (room) {
    return { name: "room", roomId: decodeURIComponent(room[1]) };
  }
  return { name: "home" };
}

export default function App() {
  const [route, setRoute] = useState<Route>(() => parseRoute());

  useEffect(() => {
    const onPopState = () => setRoute(parseRoute());
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  }, []);

  const navigate = useCallback((path: string) => {
    window.history.pushState({}, "", path);
    setRoute(parseRoute());
    window.scrollTo(0, 0);
  }, []);

  const openRoom = useCallback(
    (roomId: string) => navigate(`/room/${encodeURIComponent(roomId)}`),
    [navigate],
  );

  const goHome = useCallback(() => navigate("/"), [navigate]);

  if (route.name === "room") {
    return <Room key={route.roomId} roomId={route.roomId} onHome={goHome} />;
  }

  return <Home onOpenRoom={openRoom} />;
}
