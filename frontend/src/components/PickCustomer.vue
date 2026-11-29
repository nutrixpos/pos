<template>
    <div>
        <DataTable :value="customers" :lazy="true" :totalRecords="totalRecords" :loading="loading" :first="first"
            paginator :rows="rowsPerPage" :rowsPerPageOptions="[50, 100, 500]" @page="onPage"
            stripedRows tableStyle="min-width: 50rem" class="w-full pr-5">
            <template #header>
                <div class="flex justify-content-start">
                    <IconField iconPosition="left">
                        <InputIcon>
                            <i class="pi pi-search" />
                        </InputIcon>
                        <InputText v-model="search" @input="onSearch" :placeholder="$t('search_by_name')" />
                    </IconField>
                    <Button icon="pi pi-plus" severity="secondary" @click="add_customer_dialog=true" class="ml-2" />
                </div>
            </template>
            <Column field="name" :header="$t('name')"></Column>
            <Column field="phone" :header="$t('phone')"></Column>
            <Column field="address" :header="$t('address')"></Column>
            <Column :header="$t('actions')">
                <template #body="slotProps">
                    <ButtonGroup>
                        <Button :label="$t('choose')" severity="secondary" aria-label="Choose" @click="returnCustomer(slotProps.data)" />
                    </ButtonGroup>
                </template>
            </Column>
        </DataTable>
        <AddCustomer @update:visible="(x) => add_customer_dialog = x" :visible="add_customer_dialog" @customer-added="onCustomerAdded" />
    </div>
</template>

<script setup lang="ts">

import {ref, defineEmits, onMounted, onUnmounted} from 'vue'
import Button from 'primevue/button'
import ButtonGroup from 'primevue/buttongroup'
import InputText from 'primevue/inputtext';
import InputIcon from 'primevue/inputicon'
import IconField from 'primevue/iconfield'
import DataTable, { type DataTablePageEvent } from 'primevue/datatable';
import Column from 'primevue/column';
import axios from 'axios'
import AddCustomer from '@/components/AddCustomer.vue';
import auth from '../services/auth';


const add_customer_dialog = ref(false)
const customers = ref([])
const loading = ref(false)
const totalRecords = ref(0)
const rowsPerPage = ref(50)
const first = ref(0)
const search = ref('')

let searchTimer: ReturnType<typeof setTimeout> | null = null
let abortController: AbortController | null = null


type CustomerOption = {
    id: string
    name: string
    phone?: string
    address?: string
}

const emit = defineEmits(['returnCustomer'])


const returnCustomer = (customer: CustomerOption) => {
    emit('returnCustomer', customer)
}


const currentPage = () => Math.floor(first.value / rowsPerPage.value) + 1


const loadCustomers = (pageNumber = 1, pageSize = rowsPerPage.value, searchTerm = search.value) => {
    loading.value = true

    if (abortController) {
        abortController.abort()
    }
    const controller = new AbortController()
    abortController = controller

    axios.get(`http://${import.meta.env.VITE_APP_BACKEND_HOST}${import.meta.env.VITE_APP_MODULE_CORE_API_PREFIX}/api/customers`, {
        params: {
            'page[number]': pageNumber,
            'page[size]': pageSize,
            'filter[search]': searchTerm
        },
        headers: {
            Authorization: `Bearer ${auth.accessToken.value}`
        },
        signal: controller.signal
    })
    .then((response) => {
        if (abortController !== controller) {
            return
        }
        customers.value = response.data.data
        totalRecords.value = response.data.meta?.total_records ?? 0
    })
    .catch((err) => {
        if (!axios.isCancel(err)) {
            console.log(err)
        }
    })
    .finally(() => {
        if (abortController === controller) {
            loading.value = false
        }
    })
}


const onPage = (event: DataTablePageEvent) => {
    first.value = event.first
    rowsPerPage.value = event.rows
    loadCustomers(Math.floor(event.first / event.rows) + 1, event.rows)
}


const onSearch = () => {
    if (searchTimer) {
        clearTimeout(searchTimer)
    }
    searchTimer = setTimeout(() => {
        first.value = 0
        loadCustomers(1, rowsPerPage.value, search.value)
    }, 300)
}


const onCustomerAdded = () => {
    add_customer_dialog.value = false
    loadCustomers(currentPage(), rowsPerPage.value, search.value)
}


onMounted(() => {
    loadCustomers(1, rowsPerPage.value, '')
})

onUnmounted(() => {
    if (searchTimer) {
        clearTimeout(searchTimer)
    }
    if (abortController) {
        abortController.abort()
    }
})


</script>
