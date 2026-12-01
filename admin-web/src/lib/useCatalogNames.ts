import { useEffect, useState } from "react";
import { api } from "../api/client";
import type { CatalogItem } from "../api/types";

export type NameLookup = (slug: string) => { title: string; emoji: string };

const FALLBACK: Record<string, string> = { vk: "VK ID", yandex: "Яндекс ID", unknown: "Не указано" };

/** Maps catalog slugs (as stored in events) to human titles, including inactive items. */
export function useCatalogNames(): NameLookup {
  const [items, setItems] = useState<Map<string, CatalogItem>>(new Map());
  useEffect(() => {
    api
      .catalog()
      .then((c) => setItems(new Map([...c.occasions, ...c.genres, ...c.voices, ...c.moods].map((i) => [i.slug, i]))))
      .catch(() => {});
  }, []);
  return (slug: string) => {
    const item = items.get(slug);
    return item ? { title: item.title, emoji: item.emoji } : { title: FALLBACK[slug] ?? slug, emoji: "" };
  };
}
