import axios from 'axios';

export interface MessageRecord {
  id: string;
  category: 'todo' | 'business' | 'announcement';
  bizType: string;
  bizId: string;
  shopId: string;
  channel: string;
  title: string;
  content: string;
  status: 'unread' | 'read';
  priority: 'high' | 'normal' | 'low';
  actionPath?: string;
  actionLabel?: string;
  createdAt: string;
  readAt?: string;
}

export interface MessageListType {
  rows: MessageRecord[];
  unreadCount: number;
  categoryUnread: Record<string, number>;
}

export function queryMessageList() {
  return axios.get<MessageListType>('/api/admin/notifications');
}

interface MessageStatus {
  ids: string[];
}

export function setMessageStatus(data: MessageStatus) {
  return axios.post('/api/admin/notifications/read', data);
}

export interface ChatRecord {
  id: number;
  username: string;
  content: string;
  time: string;
  isCollect: boolean;
}

export function queryChatList() {
  return axios.post<ChatRecord[]>('/api/chat/list');
}
