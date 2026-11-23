import { useState } from "react";

function look(nick: string) {
  let hash = 2166136261;
  for (const ch of nick.toLowerCase()) {
    hash ^= ch.charCodeAt(0);
    hash = Math.imul(hash, 16777619) >>> 0;
  }
  const letters = [...nick.trim()];
  let initials = (letters[0] ?? "?").toUpperCase();
  const cut = letters.findIndex((c, i) => i > 0 && (c === "_" || c === "-" || c === "."));
  if (cut > 0 && letters[cut + 1]) initials += letters[cut + 1].toUpperCase();
  return { hue: hash % 360, initials };
}

export function Avatar({ nick, size = 20 }: { nick: string; size?: number }) {
  const [failed, setFailed] = useState(false);
  const box = { width: size, height: size };

  if (failed) {
    const { hue, initials } = look(nick);
    return (
      <span
        aria-hidden
        style={{
          ...box,
          background: `hsl(${hue} 42% 52%)`,
          fontSize: Math.round(size * 0.46),
        }}
        className="flex shrink-0 items-center justify-center rounded-[3px] font-medium text-white"
      >
        {initials}
      </span>
    );
  }

  return (
    <img
      src={`/api/players/${encodeURIComponent(nick)}/avatar`}
      alt={nick}
      width={size}
      height={size}
      loading="lazy"
      onError={() => setFailed(true)}
      style={{ ...box, imageRendering: "pixelated" }}
      className="shrink-0 rounded-[3px] bg-realce"
    />
  );
}
