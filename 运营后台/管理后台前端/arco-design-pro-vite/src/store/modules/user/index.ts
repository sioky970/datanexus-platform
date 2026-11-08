import { defineStore } from 'pinia';
import {
  login as userLogin,
  logout as userLogout,
  getUserInfo,
  LoginData,
} from '@/api/user';
import { setToken, setRefreshToken, clearToken } from '@/utils/auth';
import { removeRouteListener } from '@/utils/route-listener';
import { UserState, RoleType } from './types';
import useAppStore from '../app';

const useUserStore = defineStore('user', {
  state: (): UserState => ({
    name: undefined,
    avatar: undefined,
    job: undefined,
    organization: undefined,
    location: undefined,
    email: undefined,
    introduction: undefined,
    personalWebsite: undefined,
    jobName: undefined,
    organizationName: undefined,
    locationName: undefined,
    phone: undefined,
    registrationDate: undefined,
    accountId: undefined,
    certification: undefined,
    role: '',
  }),

  getters: {
    userInfo(state: UserState): UserState {
      return { ...state };
    },
  },

  actions: {
    switchRoles() {
      return new Promise((resolve) => {
        this.role = this.role === 'user' ? 'admin' : 'user';
        resolve(this.role);
      });
    },
    // Set user's information
    setInfo(partial: Partial<UserState>) {
      this.$patch(partial);
    },

    // Reset user's information
    resetInfo() {
      this.$reset();
    },

    // Get user's information
    async info() {
      const res = await getUserInfo();

      this.setInfo(res.data);
    },

    // Login
    async login(loginForm: LoginData) {
      try {
        const res = await userLogin(loginForm);
        setToken(res.data.token);
        if (res.data.refreshToken) {
          setRefreshToken(res.data.refreshToken);
        }
        // 从登录响应中直接设置用户信息，避免路由守卫额外调用 /api/user/info
        if (res.data.user) {
          this.setInfo({
            name: res.data.user.name,
            role: res.data.user.role as RoleType,
            email: res.data.user.email,
            phone: res.data.user.phone,
            accountId: res.data.user.id,
          });
        }
      } catch (err) {
        clearToken();
        throw err;
      }
    },
    logoutCallBack() {
      const appStore = useAppStore();
      this.resetInfo();
      clearToken();
      removeRouteListener();
      appStore.clearServerMenu();
    },
    // Logout
    async logout(shouldRequestRemote = true) {
      if (!shouldRequestRemote) {
        this.logoutCallBack();
        return;
      }
      try {
        await userLogout();
      } catch (error) {
        console.warn(
          'User logout request failed, fallback to local logout.',
          error
        );
      } finally {
        this.logoutCallBack();
      }
    },
  },
});

export default useUserStore;
