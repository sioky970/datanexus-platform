import type { RouteRecordNormalized } from 'vue-router';
import adminRoutes from './modules/admin';

export const appRoutes: RouteRecordNormalized[] =
  adminRoutes as unknown as RouteRecordNormalized[];

export const appExternalRoutes: RouteRecordNormalized[] = [];
