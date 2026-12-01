package ru.napev.app.data.repository

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import ru.napev.app.data.network.NapevApi
import ru.napev.app.data.network.apiCall
import ru.napev.app.domain.Balance
import ru.napev.app.domain.Purchase
import ru.napev.app.domain.PurchaseRequest

class BillingRepository(private val api: NapevApi) {
    private val _balance = MutableStateFlow<Balance?>(null)
    val balance: StateFlow<Balance?> = _balance

    suspend fun refresh(): Result<Balance> = apiCall { api.balance() }.onSuccess { _balance.value = it }

    suspend fun startPurchase(packageId: String): Result<Purchase> = apiCall { api.createPurchase(PurchaseRequest(packageId)) }

    suspend fun purchase(id: String): Result<Purchase> = apiCall { api.purchase(id) }

    fun clear() {
        _balance.value = null
    }
}
