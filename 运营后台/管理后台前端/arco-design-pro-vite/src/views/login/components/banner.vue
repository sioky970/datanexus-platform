<template>
  <div class="banner">
    <div class="banner-decor" aria-hidden="true">
      <div class="banner-glow banner-glow--top" />
      <div class="banner-glow banner-glow--bottom" />
      <svg class="banner-grid" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <pattern
            id="login-grid"
            width="40"
            height="40"
            patternUnits="userSpaceOnUse"
          >
            <path
              d="M 40 0 L 0 0 0 40"
              fill="none"
              stroke="white"
              stroke-width="0.5"
            />
          </pattern>
        </defs>
        <rect width="100%" height="100%" fill="url(#login-grid)" />
      </svg>
    </div>

    <div class="banner-top">
      <img class="banner-logo" alt="logo" src="/logo.png" />
    </div>

    <div class="banner-center">
      <h2 class="banner-title">{{ $t('login.banner.slogan1') }}</h2>
      <p class="banner-desc">{{ $t('login.banner.subSlogan1') }}</p>
      <ul class="banner-list">
        <li v-for="item in featureList" :key="item" class="banner-list-item">
          <span class="banner-list-dot" />
          <span class="banner-list-text">{{ item }}</span>
        </li>
      </ul>
    </div>

    <div class="banner-bottom">
      <p class="banner-copy">© 2026 京策云图 DataNexus 管理后台 · 保留所有权利</p>
    </div>
  </div>
</template>

<script lang="ts" setup>
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';

  const { t } = useI18n();
  const featureList = computed(() => [
    t('login.banner.subSlogan2'),
    t('login.banner.subSlogan3'),
  ]);
</script>

<style lang="less" scoped>
  .banner {
    position: relative;
    display: flex;
    flex-direction: column;
    width: 430px;
    padding: 32px;
    overflow: hidden;
    background: linear-gradient(163.85deg, #06204d 0%, #00308f 55%, #0d3bbf 100%);

    &-top {
      position: relative;
      z-index: 1;
    }

    &-logo {
      display: block;
      width: auto;
      height: 72px;
      mix-blend-mode: screen;
      -webkit-user-select: none;
      user-select: none;
    }

    &-center {
      position: relative;
      z-index: 1;
      display: flex;
      flex: 1;
      flex-direction: column;
      justify-content: center;
    }

    &-title {
      margin: 0;
      color: #fff;
      font-size: 26px;
      font-weight: 600;
      line-height: 1.3;
    }

    &-desc {
      margin: 12px 0 24px;
      color: rgba(255, 255, 255, 0.72);
      font-size: 14px;
      line-height: 1.6;
    }

    &-list {
      display: flex;
      flex-direction: column;
      gap: 14px;
      margin: 0;
      padding: 0;
      list-style: none;

      &-item {
        display: flex;
        align-items: center;
        gap: 10px;
        color: rgba(255, 255, 255, 0.78);
        font-size: 13px;
        line-height: 1.4;
      }

      &-dot {
        flex-shrink: 0;
        width: 7px;
        height: 7px;
        border-radius: 50%;
        background: #6adfff;
        box-shadow: 0 0 0 3px rgba(106, 223, 255, 0.22);
      }
    }

    &-bottom {
      position: relative;
      z-index: 1;
    }

    &-copy {
      margin: 0;
      color: rgba(255, 255, 255, 0.35);
      font-size: 12px;
    }
  }

  .banner-decor {
    position: absolute;
    inset: 0;
    z-index: 0;
    pointer-events: none;
  }

  .banner-glow {
    position: absolute;
    border-radius: 50%;
    filter: blur(48px);

    &--top {
      top: -12%;
      right: -18%;
      width: 320px;
      height: 320px;
      background: rgba(255, 255, 255, 0.06);
    }

    &--bottom {
      bottom: -8%;
      left: -12%;
      width: 280px;
      height: 280px;
      background: rgba(106, 223, 255, 0.1);
    }
  }

  .banner-grid {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    opacity: 0.08;
  }
</style>