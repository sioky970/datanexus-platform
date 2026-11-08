import axios from 'axios';
import type { RouteRecordNormalized } from 'vue-router';
import { UserState } from '@/store/modules/user/types';

export interface LoginData {
  username: string;
  password: string;
}

export interface LoginUser {
  id: string;
  username: string;
  name: string;
  role: string;
  email: string;
  phone: string;
}

export interface LoginRes {
  token: string;
  tokenType: string;
  expiresAt: string;
  permissions: string[];
  user: LoginUser;
  refreshToken: string;
  refreshExpiresAt: string;
}
export function login(data: LoginData) {
  return axios.post<LoginRes>('/api/user/login', data);
}

export function logout() {
  return axios.post<LoginRes>('/api/user/logout');
}

export function getUserInfo() {
  return axios.post<UserState>('/api/user/info');
}

// 后台 access token 过期时，用 refresh token 换取新会话
export function adminRefresh(refreshToken: string) {
  return axios.post<LoginRes>('/api/admin/auth/refresh', { refreshToken });
}

export function getMenuList() {
  return axios.post<RouteRecordNormalized[]>('/api/user/menu');
}
