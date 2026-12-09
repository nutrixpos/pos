<template>
    <div>
        <div v-if="loadError" class="flex align-items-center gap-2 mb-2">
            <span class="text-red-500">{{ loadError }}</span>
            <Button label="Retry" icon="pi pi-refresh" severity="secondary" size="small" @click="retryLoad" />
        </div>
        <DataTable :value="products" :lazy="true" :totalRecords="totalRecords" :loading="loading" :first="first"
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
                </div>
            </template>
            <Column field="name" :header="$t('name')"></Column>
            <Column :header="$t('category',3)">
                <template #body="slotProps">
                    <div class="flex flex-wrap gap-1">
                        <Tag v-for="category in slotProps.data.categories" :key="category.id" :value="category.name" severity="secondary" />
                    </div>
                </template>
            </Column>
            <Column :header="$t('actions')">
                <template #body="slotProps">
                    <ButtonGroup>
                        <Button icon="pi pi-plus" :label="$t('add')" severity="secondary" aria-label="Ddd" @click="returnProduct(slotProps.data)" />
                    </ButtonGroup>
                </template>
            </Column>
        </DataTable>
    </div>
</template>

<script setup lang="ts">

import {ref, watch, defineEmits, onMounted, onUnmounted} from 'vue'
import Button from 'primevue/button'
import InputText from 'primevue/inputtext';
import InputIcon from 'primevue/inputicon'
import IconField from 'primevue/iconfield'
import DataTable, { type DataTablePageEvent } from 'primevue/datatable';
import Column from 'primevue/column';
import Tag from 'primevue/tag';
import axios from 'axios'
import auth from '../services/auth';


const products = ref([])
const loading = ref(false)
const loadError = ref('')
const totalRecords = ref(0)
const rowsPerPage = ref(50)
const first = ref(0)
const search = ref('')

let searchTimer: ReturnType<typeof setTimeout> | null = null
let abortController: AbortController | null = null
let lastRequest = { pageNumber: 1, pageSize: rowsPerPage.value, searchTerm: '' }


type ProductOption = {
    id: string
    name: string
}


const props = defineProps<{
    excludeIds?: string[]
}>()

const emit = defineEmits(['returnProduct'])


const returnProduct = (product: ProductOption) => {
    emit('returnProduct', product)
}


const loadProducts = (pageNumber = 1, pageSize = rowsPerPage.value, searchTerm = search.value) => {
    lastRequest = { pageNumber, pageSize, searchTerm }
    loading.value = true
    loadError.value = ''

    if (abortController) {
        abortController.abort()
    }
    const controller = new AbortController()
    abortController = controller

    axios.get(`http://${import.meta.env.VITE_APP_BACKEND_HOST}${import.meta.env.VITE_APP_MODULE_CORE_API_PREFIX}/api/products`, {
        params: {
            'page[number]': pageNumber,
            'page[size]': pageSize,
            'filter[search]': searchTerm,
            'filter[exclude_ids]': (props.excludeIds ?? []).join(',')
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
        products.value = response.data.data
        totalRecords.value = response.data.meta?.total_records ?? 0
    })
    .catch((err) => {
        if (axios.isCancel(err)) {
            return
        }
        if (abortController !== controller) {
            return
        }
        console.log(err)
        products.value = []
        totalRecords.value = 0
        loadError.value = 'Failed to load products.'
    })
    .finally(() => {
        if (abortController === controller) {
            loading.value = false
        }
    })
}


const retryLoad = () => {
    loadProducts(lastRequest.pageNumber, lastRequest.pageSize, lastRequest.searchTerm)
}


const onPage = (event: DataTablePageEvent) => {
    first.value = event.first
    rowsPerPage.value = event.rows
    loadProducts(Math.floor(event.first / event.rows) + 1, event.rows)
}


const onSearch = () => {
    if (searchTimer) {
        clearTimeout(searchTimer)
    }
    searchTimer = setTimeout(() => {
        first.value = 0
        loadProducts(1, rowsPerPage.value, search.value)
    }, 300)
}


watch(() => (props.excludeIds ?? []).join(','), () => {
    // Keep the dialog open and stay on the current page after a product is
    // picked; the newly excluded item is removed by the refreshed response.
    const page = Math.floor(first.value / rowsPerPage.value) + 1
    loadProducts(page, rowsPerPage.value, search.value)
})

onMounted(() => {
    loadProducts(1, rowsPerPage.value, '')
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
