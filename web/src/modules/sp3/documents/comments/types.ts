export interface ReactionUser {
  user_id: number;
  username: string;
}

export interface Reaction {
  emoji: string;
  count: number;
  reacted_by_me: boolean;
  users: ReactionUser[];
}

export interface Comment {
  id: number;
  document_id: number;
  parent_id: number | null;
  anchor_id: string | null;
  anchor_quote: string | null;
  author_id: number;
  author_username: string;
  body: string;
  resolved_at: string | null;
  resolved_by: number | null;
  edited_at: string | null;
  deleted_at: string | null;
  created_at: string;
  reactions: Reaction[];
  replies?: Comment[];
}

export const ALLOWED_EMOJIS = ['👍', '❤️', '😄', '🎉', '😕', '👀'] as const;
export type AllowedEmoji = typeof ALLOWED_EMOJIS[number];

export interface CreateCommentInput {
  anchor_id?: string;
  anchor_quote?: string;
  parent_id?: number;
  body: string;
}

export interface UpdateCommentInput {
  body?: string;
  resolved?: boolean;
}
