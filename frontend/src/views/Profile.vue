<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'
import { useAuth } from '../stores'

const auth = useAuth()
const saving = ref(false)
const form = reactive({ username: '', oldPassword: '', password: '', confirm: '' })

const changed = computed(() =>
  form.username.trim() !== (auth.user?.username || '') || !!form.password,
)

onMounted(() => { form.username = auth.user?.username || '' })

async function save() {
  if (!auth.user) return
  if (!changed.value) { ElMessage.warning('没有需要修改的内容'); return }
  if (!form.oldPassword) { ElMessage.warning('请输入当前密码'); return }
  if (form.password && form.password.length < 6) { ElMessage.warning('新密码至少 6 位'); return }
  if (form.password !== form.confirm) { ElMessage.warning('两次输入的新密码不一致'); return }

  saving.value = true
  try {
    const username = form.username.trim()
    const user = await api.users.update(auth.user.id, {
      username: username === auth.user.username ? undefined : username,
      password: form.password || undefined,
      old_password: form.oldPassword,
    })
    auth.user = user
    form.oldPassword = ''
    form.password = ''
    form.confirm = ''
    ElMessage.success('账号已更新')
  } catch (e: any) {
    ElMessage.error(e.message)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h1>账号设置</h1>
        <div class="desc">修改当前登录账号的账号名和密码</div>
      </div>
    </div>

    <div class="card" style="max-width: 560px">
      <el-form label-width="110px">
        <el-form-item label="当前账号">
          <el-tag size="small" type="info">{{ auth.user?.username }}</el-tag>
        </el-form-item>
        <el-form-item label="新账号名">
          <el-input v-model="form.username" placeholder="留空表示不修改账号名" />
        </el-form-item>
        <el-form-item label="当前密码">
          <el-input v-model="form.oldPassword" type="password" show-password placeholder="修改账号名或密码都需要验证" />
        </el-form-item>
        <el-form-item label="新密码">
          <el-input v-model="form.password" type="password" show-password placeholder="不填表示不修改密码" />
        </el-form-item>
        <el-form-item label="确认新密码">
          <el-input v-model="form.confirm" type="password" show-password placeholder="再次输入新密码" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="saving" :disabled="!changed" @click="save">保存修改</el-button>
        </el-form-item>
      </el-form>
      <div class="small muted">新账号名不能与其他用户重复；修改成功后当前会话会继续保留。</div>
    </div>
  </div>
</template>
