export interface LinkItem {
  id: string
  code: string
  short_url: string
  privacy_mode: 'quick' | 'e2ee'
  status: string
  expires_at: string | null
  max_uses: number | null
  use_count: number
  created_at: string
  updated_at: string
}

export interface LinksResponse {
  links: LinkItem[]
  total: number
  page: number
  per_page: number
}

export interface DailyStat {
  day: string
  clicks: number
}

export interface LinkStatsResponse {
  link_id: string
  total_clicks: number
  daily_stats: DailyStat[]
}

export interface CiphertextResponse {
  code: string
  ciphertext: string
  nonce: string
  format_version: number
  privacy_mode: 'quick' | 'e2ee'
  expires_at: string | null
  max_uses: number | null
  use_count: number
}
