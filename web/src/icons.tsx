import {
  Activity as LuActivity,
  ArrowLeft as LuArrowLeft,
  Check as LuCheck,
  ChevronRight as LuChevronRight,
  Copy as LuCopy,
  Download as LuDownload,
  Eye as LuEye,
  Gamepad2 as LuGamepad,
  KeyRound as LuKey,
  Link as LuLink,
  LogOut as LuLogout,
  Menu as LuMenu,
  Package as LuPackage,
  Play as LuPlay,
  Plus as LuPlus,
  PlusCircle as LuPlusCircle,
  RefreshCw as LuRefresh,
  RotateCcw as LuRestart,
  Search as LuSearch,
  Settings as LuSettings,
  Square as LuStop,
  Trash2 as LuTrash,
  Users as LuUsers,
  X as LuClose,
} from "lucide-react";
import type { ComponentType } from "react";
import { pixelPaths } from "./icons-pixel";
import { currentUi } from "./variant";

export interface IconProps {
  size?: number;
  strokeWidth?: number;
  className?: string;
}

// O pixelarticons é desenhado numa grade de 24: em tamanhos que não são
// múltiplos de 12 ele sai borrado, então o ícone pixel arredonda para a grade
// mais perto em vez de encolher pela metade de um pixel.
function pixelSize(size: number) {
  return size <= 17 ? 12 : 24;
}

function make(name: string, Lucide: ComponentType<IconProps>) {
  return function Icon({ size = 16, strokeWidth, className }: IconProps) {
    if (currentUi() !== "pixel" || !pixelPaths[name]) {
      return <Lucide size={size} strokeWidth={strokeWidth} className={className} />;
    }
    const s = pixelSize(size);
    return (
      <svg
        width={s}
        height={s}
        viewBox="0 0 24 24"
        fill="currentColor"
        shapeRendering="crispEdges"
        aria-hidden="true"
        className={className}
      >
        {pixelPaths[name].map((d) => (
          <path key={d} d={d} />
        ))}
      </svg>
    );
  };
}

export const Activity = make("activity", LuActivity);
export const ArrowLeft = make("arrowLeft", LuArrowLeft);
export const Check = make("check", LuCheck);
export const ChevronRight = make("chevronRight", LuChevronRight);
export const Copy = make("copy", LuCopy);
export const Download = make("download", LuDownload);
export const Eye = make("eye", LuEye);
export const Gamepad = make("gamepad", LuGamepad);
export const KeyRound = make("key", LuKey);
export const LinkIcon = make("link", LuLink);
export const LogOut = make("logout", LuLogout);
export const Menu = make("menu", LuMenu);
export const Package = make("package", LuPackage);
export const Play = make("play", LuPlay);
export const Plus = make("plus", LuPlus);
export const PlusCircle = make("plusCircle", LuPlusCircle);
export const RefreshCw = make("restart", LuRefresh);
export const RotateCcw = make("restart", LuRestart);
export const Search = make("search", LuSearch);
export const Settings = make("settings", LuSettings);
export const Square = make("stop", LuStop);
export const Trash2 = make("trash", LuTrash);
export const Users = make("users", LuUsers);
export const X = make("close", LuClose);
