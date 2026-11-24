import { createRouter, createWebHashHistory } from 'vue-router';
import AppLayout from '../layout/AppLayout.vue';
import Dashboard from '../views/Dashboard.vue';
import Browser from '../views/Browser.vue';
import Stores from '../views/Stores.vue';
import Tasks from '../views/Tasks.vue';
import Results from '../views/Results.vue';
import Settings from '../views/Settings.vue';

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    {
      path: '/',
      component: AppLayout,
      children: [
        { path: '', name: 'dashboard', component: Dashboard },
        { path: 'browser', name: 'browser', component: Browser },
        { path: 'stores', name: 'stores', component: Stores },
        { path: 'tasks', name: 'tasks', component: Tasks },
        { path: 'results', name: 'results', component: Results },
        { path: 'settings', name: 'settings', component: Settings },
      ],
    },
  ],
});

export default router;
