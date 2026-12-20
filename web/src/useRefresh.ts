import { useRouter } from "@tanstack/react-router";
import { useState } from "react";
import { announce } from "./Announcer";

export function useRefresh() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);

  async function refresh() {
    setBusy(true);
    try {
      await router.invalidate();
      announce("Refreshed");
    } finally {
      setBusy(false);
    }
  }

  return { busy, refresh };
}
