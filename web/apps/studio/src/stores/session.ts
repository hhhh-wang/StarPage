import { defineStore } from "pinia";

type SessionState = {
  signedIn: boolean;
  displayName: string;
  points: number;
};

export const useSessionStore = defineStore("session", {
  state: (): SessionState => ({
    signedIn: false,
    displayName: "访客",
    points: 0,
  }),
});
