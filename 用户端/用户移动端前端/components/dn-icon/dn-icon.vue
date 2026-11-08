<template>
	<text
		class="uniui-icon"
		:class="'uniui-' + type"
		:style="{
			fontSize: size + 'rpx',
			color: color,
			lineHeight: 1
		}"
	></text>
</template>

<script>
export default {
	name: 'DnIcon',
	props: {
		type: {
			type: String,
			default: 'help'
		},
		size: {
			type: [Number, String],
			default: 40
		},
		color: {
			type: String,
			default: '#94a3b8'
		}
	}
}
</script>

<style>
/* 引入字体 */
@font-face {
	font-family: uniicons;
	font-weight: normal;
	font-style: normal;
	src: url('/static/fonts/uniicons.ttf') format('truetype');
}

.uniui-icon {
	font-family: uniicons;
	display: inline-block;
}
</style>
