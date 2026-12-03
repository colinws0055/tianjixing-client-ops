<script lang="ts" setup>
import type { VbenFormSchema } from '@vben/common-ui';

import { computed, h, onMounted, ref } from 'vue';

import { AuthenticationLogin, z } from '@vben/common-ui';
import { $t } from '@vben/locales';
import { ElMessage } from 'element-plus';

import { getCaptchaApi } from '#/api';
import type { CaptchaResult } from '#/api';
import { useAuthStore } from '#/store';

defineOptions({ name: 'Login' });

const authStore = useAuthStore();

// 验证码状态：base64 图片与 captcha id（登录时作为 uuid 回传）。prod/test 模式
// 后端强制校验验证码（dev 模式后端跳过校验但接口照常发码），前端始终走真实流程。
const captcha = ref<CaptchaResult>({ data: '', id: '' });
const captchaLoading = ref(false);

async function refreshCaptcha() {
  captchaLoading.value = true;
  try {
    captcha.value = await getCaptchaApi();
  } catch {
    ElMessage.error('验证码获取失败，请点击图片重试');
  } finally {
    captchaLoading.value = false;
  }
}

// 登录提交：表单值只有 username/password/code，uuid（captcha id）由
// 验证码状态注入——后端四字段均必填（binding:required），prod 模式还要用这对
// code/uuid 做真实验证码校验。
// 登录失败后当前验证码已被后端销毁（verify 即 clear），必须换一张再试。
function onLoginSubmit(params: Record<string, any>) {
  const result = authStore.authLogin({ ...params, uuid: captcha.value.id });
  void Promise.resolve(result).then((res) => {
    if (!res?.loginSuccess) {
      refreshCaptcha();
    }
  });
}

onMounted(() => {
  refreshCaptcha();
});

const formSchema = computed((): VbenFormSchema[] => {
  return [
    {
      component: 'VbenInput',
      componentProps: {
        placeholder: $t('authentication.usernameTip'),
      },
      fieldName: 'username',
      label: $t('authentication.username'),
      rules: z.string().min(1, { message: $t('authentication.usernameTip') }),
    },
    {
      component: 'VbenInputPassword',
      componentProps: {
        placeholder: $t('authentication.password'),
      },
      fieldName: 'password',
      label: $t('authentication.password'),
      rules: z.string().min(1, { message: $t('authentication.passwordTip') }),
    },
    {
      component: 'Input',
      componentProps: {
        autocomplete: 'off',
        maxlength: 4,
        placeholder: '验证码',
      },
      fieldName: 'code',
      label: '验证码',
      // 验证码图片嵌在输入框 append 插槽（Element Plus ElInput），点击换一张。
      // 外层函数体内读取 captcha 使表单内部的内容 computed 追踪到验证码状态，
      // 图片刷新后槽内容才会重渲染；content 经 VbenRenderContent 以函数式组件
      // 方案渲染，必须返回 h() 的 vnode 而非组件名+props 对象。
      renderComponentContent: () => {
        const current = captcha.value;
        return {
          append: () =>
            h(
              'img',
              {
                alt: '验证码',
                class: 'h-[30px] w-[100px] cursor-pointer rounded',
                onClick: refreshCaptcha,
                src: current.data,
                style: captchaLoading.value ? { opacity: '0.5' } : undefined,
                title: '点击换一张',
              },
            ),
        };
      },
      rules: z.string().min(1, { message: '请输入验证码' }),
    },
  ];
});
</script>

<template>
  <AuthenticationLogin
    :form-schema="formSchema"
    :loading="authStore.loginLoading"
    :show-code-login="false"
    :show-forget-password="false"
    :show-qrcode-login="false"
    :show-register="false"
    :show-third-party-login="false"
    @submit="onLoginSubmit"
  />
</template>
