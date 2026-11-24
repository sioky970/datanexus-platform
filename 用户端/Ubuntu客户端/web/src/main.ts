import { createApp } from 'vue';
import ArcoVue from '@arco-design/web-vue';
import ArcoVueIcon from '@arco-design/web-vue/es/icon';
import '@arco-design/web-vue/dist/arco.css';
import './styles.css';
import App from './App.vue';
import router from './router';

document.body.setAttribute('arco-theme', 'dark');

createApp(App).use(ArcoVue).use(ArcoVueIcon).use(router).mount('#app');
