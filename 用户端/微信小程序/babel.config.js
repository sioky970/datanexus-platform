// Taro 编译期 Babel 配置：由 babel-preset-taro 统一接管 TS / JSX / 小程序转换
module.exports = {
  presets: [
    [
      'taro',
      {
        framework: 'react',
        ts: true,
        compiler: 'webpack5',
      },
    ],
  ],
}
