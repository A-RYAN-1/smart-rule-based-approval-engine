import api, { unwrap } from '@/lib/api';

export interface HomeCard {
  rows: Record<string, string | number | null>[] | null;
  error: boolean;
}

/** GET /api/home: only the cards the signed-in role may see. */
export async function getHomeCards(): Promise<Record<string, HomeCard>> {
  const response = await api.get<unknown>('/home');
  return unwrap<{ cards: Record<string, HomeCard> }>(response.data).cards;
}
