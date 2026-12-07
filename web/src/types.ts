export type User = {
  id: string
  username: string
  displayName: string
  isAdmin: boolean
  disabled: boolean
  createdAt?: string
}

export type BoardSummary = {
  id: string
  title: string
  visibility: 'shop' | 'members'
  archived: boolean
  position: number
  listCount: number
  cardCount: number
  updatedAt: string
}

export type Board = {
  id: string
  title: string
  visibility: 'shop' | 'members'
  archived: boolean
  position: number
  revision: number
  createdBy?: string
  createdAt: string
  updatedAt: string
}

export type BoardList = {
  id: string
  boardId: string
  title: string
  position: number
  archived: boolean
}

export type Label = {
  id: string
  boardId?: string
  name: string
  color: string
}

export type Member = {
  id: string
  username: string
  displayName: string
  role: string
}

export type CardSummary = {
  id: string
  boardId: string
  listId: string
  title: string
  description: string
  dueAt: string
  position: number
  archived: boolean
  labels: Label[]
  memberIds: string[]
  checkDone: number
  checkTotal: number
  commentCount: number
  attachmentCount: number
  updatedAt: string
}

export type BoardPayload = {
  changed?: boolean
  revision: number
  board: Board
  lists: BoardList[]
  cards: CardSummary[]
  labels: Label[]
  members: Member[]
  users: User[]
}

export type CheckItem = {
  id: string
  title: string
  done: boolean
  position: number
}

export type Checklist = {
  id: string
  title: string
  position: number
  items: CheckItem[]
}

export type Comment = {
  id: string
  body: string
  createdAt: string
  user: { id: string; username: string; displayName: string } | null
}

export type Attachment = {
  id: string
  cardId: string
  filename: string
  mime: string
  size: number
  createdBy?: string
  createdAt: string
}

export type CardDetail = {
  card: CardSummary
  checklists: Checklist[]
  comments: Comment[]
  attachments: Attachment[]
  revision: number
}

export type HomePayload = {
  changed?: boolean
  revision: number
  boards?: BoardSummary[]
  archived?: BoardSummary[]
}
