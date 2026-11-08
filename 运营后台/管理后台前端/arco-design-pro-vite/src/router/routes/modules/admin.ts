import { DEFAULT_LAYOUT } from '../base';
import { AppRouteRecordRaw } from '../types';

const adminRoutes: AppRouteRecordRaw[] = [
  {
    path: '/dashboard',
    name: 'dashboard',
    component: DEFAULT_LAYOUT,
    redirect: '/dashboard/overview',
    meta: {
      locale: 'menu.dashboard',
      requiresAuth: true,
      icon: 'icon-dashboard',
      order: 0,
      roles: ['*'],
    },
    children: [
      {
        path: 'overview',
        name: 'DashboardOverview',
        component: () => import('@/views/admin/dashboard/index.vue'),
        meta: {
          locale: 'menu.dashboard.overview',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'todo',
        name: 'DashboardTodo',
        component: () => import('@/views/admin/dashboard/todo.vue'),
        meta: {
          locale: 'menu.dashboard.todo',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/merchant',
    name: 'merchant',
    component: DEFAULT_LAYOUT,
    redirect: '/merchant/list',
    meta: {
      locale: 'menu.merchant',
      requiresAuth: true,
      icon: 'icon-user-group',
      order: 1,
      roles: ['*'],
    },
    children: [
      {
        path: 'list',
        name: 'MerchantList',
        component: () => import('@/views/admin/merchant/list.vue'),
        meta: {
          locale: 'menu.merchant.list',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: ':id',
        name: 'MerchantDetail',
        component: () => import('@/views/admin/merchant/detail.vue'),
        meta: {
          locale: 'menu.merchant.detail',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/merchant/list',
        },
      },
      {
        path: 'store',
        name: 'MerchantStore',
        component: () => import('@/views/admin/merchant/store.vue'),
        meta: {
          locale: 'menu.merchant.store',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/merchant/list',
        },
      },
      {
        path: 'tag',
        name: 'MerchantTag',
        component: () => import('@/views/admin/merchant/tag.vue'),
        meta: {
          locale: 'menu.merchant.tag',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/merchant/list',
        },
      },
      {
        path: 'collect-script',
        name: 'CollectScript',
        component: () => import('@/views/admin/merchant/collect-script.vue'),
        meta: {
          locale: 'menu.merchant.collectscript',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'client-log',
        name: 'ClientLog',
        component: () => import('@/views/admin/merchant/client-log.vue'),
        meta: {
          locale: 'menu.merchant.clientlog',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'dev-mode-password',
        name: 'DevModePassword',
        component: () => import('@/views/admin/merchant/dev-mode-password.vue'),
        meta: {
          locale: 'menu.merchant.devmodepassword',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/ticket',
    name: 'ticket',
    component: DEFAULT_LAYOUT,
    redirect: '/ticket/list',
    meta: {
      locale: 'menu.ticket',
      requiresAuth: true,
      icon: 'icon-list',
      order: 2,
      roles: ['*'],
    },
    children: [
      {
        path: 'list',
        name: 'TicketList',
        component: () => import('@/views/admin/ticket/list.vue'),
        meta: {
          locale: 'menu.ticket.list',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: ':id',
        name: 'TicketDetail',
        component: () => import('@/views/admin/ticket/detail.vue'),
        meta: {
          locale: 'menu.ticket.detail',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/ticket/list',
        },
      },
      {
        path: 'sla',
        name: 'TicketSla',
        component: () => import('@/views/admin/ticket/sla.vue'),
        meta: {
          locale: 'menu.ticket.sla',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'service-stats',
        name: 'TicketServiceStats',
        component: () => import('@/views/admin/ticket/service-stats.vue'),
        meta: {
          locale: 'menu.ticket.stats',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/ai',
    name: 'ai',
    component: DEFAULT_LAYOUT,
    redirect: '/ai/request-log',
    meta: {
      locale: 'menu.ai',
      requiresAuth: true,
      icon: 'icon-robot',
      order: 3,
      roles: ['*'],
    },
    children: [
      {
        path: 'request-log',
        name: 'AiRequestLog',
        component: () => import('@/views/admin/ai/request-log.vue'),
        meta: {
          locale: 'menu.ai.request',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'cost',
        name: 'AiCost',
        component: () => import('@/views/admin/ai/cost.vue'),
        meta: {
          locale: 'menu.ai.cost',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'token',
        name: 'AiToken',
        component: () => import('@/views/admin/ai/token.vue'),
        meta: {
          locale: 'menu.ai.token',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'api-key',
        name: 'AiApiKey',
        component: () => import('@/views/admin/ai/api-key.vue'),
        meta: {
          locale: 'menu.ai.apikey',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'audit',
        name: 'AiAudit',
        component: () => import('@/views/admin/ai/audit.vue'),
        meta: {
          locale: 'menu.ai.audit',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/workflow',
    name: 'workflow',
    component: DEFAULT_LAYOUT,
    redirect: '/workflow/list',
    meta: {
      locale: 'menu.workflow',
      requiresAuth: true,
      icon: 'icon-branch',
      order: 4,
      roles: ['*'],
    },
    children: [
      {
        path: 'list',
        name: 'WorkflowList',
        component: () => import('@/views/admin/workflow/list.vue'),
        meta: {
          locale: 'menu.workflow.list',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: ':id',
        name: 'WorkflowDesigner',
        component: () => import('@/views/admin/workflow/detail.vue'),
        meta: {
          locale: 'menu.workflow.designer',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/workflow/list',
        },
      },
      {
        path: ':id/test',
        name: 'WorkflowTest',
        component: () => import('@/views/admin/workflow/test.vue'),
        meta: {
          locale: 'menu.workflow.test',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/workflow/list',
        },
      },
      {
        path: ':id/version',
        name: 'WorkflowVersion',
        component: () => import('@/views/admin/workflow/version.vue'),
        meta: {
          locale: 'menu.workflow.version',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/workflow/list',
        },
      },
      {
        path: 'run-log',
        name: 'WorkflowRunLog',
        component: () => import('@/views/admin/workflow/run-log.vue'),
        meta: {
          locale: 'menu.workflow.runlog',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'node-template',
        name: 'WorkflowNodeTemplate',
        component: () => import('@/views/admin/workflow/node-template.vue'),
        meta: {
          locale: 'menu.workflow.node',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/data',
    name: 'data',
    component: DEFAULT_LAYOUT,
    redirect: '/data/upload',
    meta: {
      locale: 'menu.data',
      requiresAuth: true,
      icon: 'icon-storage',
      order: 5,
      roles: ['*'],
    },
    children: [
      {
        path: 'upload',
        name: 'DataUpload',
        component: () => import('@/views/admin/data/upload.vue'),
        meta: {
          locale: 'menu.data.upload',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'reduction-task',
        name: 'DataReductionTask',
        component: () => import('@/views/admin/data/reduction-task.vue'),
        meta: {
          locale: 'menu.data.reduction',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'knowledge/list',
        name: 'KnowledgeList',
        component: () => import('@/views/admin/data/knowledge/list.vue'),
        meta: {
          locale: 'menu.data.knowledge',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'sample/list',
        name: 'SampleList',
        component: () => import('@/views/admin/data/sample/list.vue'),
        meta: {
          locale: 'menu.data.sample',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'evaluation/list',
        name: 'EvaluationList',
        component: () => import('@/views/admin/data/evaluation/list.vue'),
        meta: {
          locale: 'menu.data.evaluation',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/billing',
    name: 'billing',
    component: DEFAULT_LAYOUT,
    redirect: '/billing/package',
    meta: {
      locale: 'menu.billing',
      requiresAuth: true,
      icon: 'icon-book',
      order: 6,
      roles: ['*'],
    },
    children: [
      {
        path: 'package',
        name: 'BillingPackage',
        component: () => import('@/views/admin/billing/package.vue'),
        meta: {
          locale: 'menu.billing.package',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'ledger',
        name: 'BillingLedger',
        component: () => import('@/views/admin/billing/ledger.vue'),
        meta: {
          locale: 'menu.billing.ledger',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'quota',
        name: 'BillingQuota',
        component: () => import('@/views/admin/billing/quota.vue'),
        meta: {
          locale: 'menu.billing.quota',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'profit',
        name: 'BillingProfit',
        component: () => import('@/views/admin/billing/profit.vue'),
        meta: {
          locale: 'menu.billing.profit',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/file',
    name: 'file',
    component: DEFAULT_LAYOUT,
    redirect: '/file/list',
    meta: {
      locale: 'menu.file',
      requiresAuth: true,
      icon: 'icon-file',
      order: 7,
      roles: ['*'],
    },
    children: [
      {
        path: 'list',
        name: 'FileList',
        component: () => import('@/views/admin/file/list.vue'),
        meta: {
          locale: 'menu.file.list',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'attachment',
        name: 'FileAttachment',
        component: () => import('@/views/admin/file/attachment.vue'),
        meta: {
          locale: 'menu.file.attachment',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'object-storage',
        name: 'FileObjectStorage',
        component: () => import('@/views/admin/file/object-storage.vue'),
        meta: {
          locale: 'menu.file.storage',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: ':id',
        name: 'FileDetail',
        component: () => import('@/views/admin/file/detail.vue'),
        meta: {
          locale: 'menu.file.list',
          requiresAuth: true,
          roles: ['*'],
          hideInMenu: true,
          activeMenu: '/file/list',
        },
      },
    ],
  },
  {
    path: '/system',
    name: 'system',
    component: DEFAULT_LAYOUT,
    redirect: '/system/notification',
    meta: {
      locale: 'menu.system',
      requiresAuth: true,
      icon: 'icon-settings',
      order: 8,
      roles: ['*'],
    },
    children: [
      {
        path: 'notification',
        name: 'SystemNotification',
        component: () => import('@/views/admin/system/notification.vue'),
        meta: {
          locale: 'menu.system.notification',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'role',
        name: 'SystemRole',
        component: () => import('@/views/admin/system/role.vue'),
        meta: {
          locale: 'menu.system.role',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'audit',
        name: 'SystemAudit',
        component: () => import('@/views/admin/system/audit.vue'),
        meta: {
          locale: 'menu.system.audit',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'settings',
        name: 'SystemSettings',
        component: () => import('@/views/admin/system/settings.vue'),
        meta: {
          locale: 'menu.system.settings',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
  {
    path: '/register',
    name: 'register',
    component: DEFAULT_LAYOUT,
    redirect: '/register/invite',
    meta: {
      locale: 'menu.register',
      requiresAuth: true,
      icon: 'icon-user-add',
      order: 9,
      roles: ['*'],
    },
    children: [
      {
        path: 'invite',
        name: 'RegisterInvite',
        component: () => import('@/views/admin/register/invite-codes.vue'),
        meta: {
          locale: 'menu.register.invite',
          requiresAuth: true,
          roles: ['*'],
        },
      },
      {
        path: 'legal',
        name: 'RegisterLegal',
        component: () => import('@/views/admin/register/legal-documents.vue'),
        meta: {
          locale: 'menu.register.legal',
          requiresAuth: true,
          roles: ['*'],
        },
      },
    ],
  },
];

export default adminRoutes;
