/** What the side panel shows. */
export type Selection =
  | { kind: "country"; iso2: string }
  | { kind: "airport"; iata: string }
  | { kind: "route"; id: string }
  | { kind: "plane"; id: string };
