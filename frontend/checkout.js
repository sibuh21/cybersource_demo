/**
 * CyberSource Secure Acceptance Hosted Checkout - Frontend Logic
 * 
 * Flow:
 * 1. Customer fills in amount/currency on our checkout page
 * 2. Frontend calls our backend POST /api/checkout to get signed form fields
 * 3. Frontend creates a hidden form and auto-submits it to CyberSource's hosted page
 * 4. Customer enters card details on CyberSource's secure page
 * 5. CyberSource processes payment and redirects back to our return URL
 */

document.addEventListener('DOMContentLoaded', () => {
    const checkoutForm = document.getElementById('checkout-form');
    const payButton = document.getElementById('pay-button');
    const btnText = payButton.querySelector('.btn-text');
    const btnLoader = payButton.querySelector('.btn-loader');
    const amountInput = document.getElementById('amount');
    const currencySelect = document.getElementById('currency');
    const itemPriceDisplay = document.getElementById('item-price-display');
    const totalDisplay = document.getElementById('total-display');

    // Currency symbols mapping
    const currencySymbols = {
        'USD': '$',
        'EUR': '€',
        'GBP': '£',
        'ETB': 'ETB ',
        'CAD': 'CA$',
        'AUD': 'A$'
    };

    // Update price display when amount changes
    function updatePriceDisplay() {
        const amount = parseFloat(amountInput.value) || 0;
        const currency = currencySelect.value;
        const symbol = currencySymbols[currency] || '$';
        const formatted = `${symbol}${amount.toFixed(2)}`;
        itemPriceDisplay.textContent = formatted;
        totalDisplay.textContent = formatted;
    }

    amountInput.addEventListener('input', updatePriceDisplay);
    currencySelect.addEventListener('change', updatePriceDisplay);

    // Handle checkout form submission
    checkoutForm.addEventListener('submit', async (e) => {
        e.preventDefault();

        const data = {
            amount: amountInput.value,
            currency: currencySelect.value,
            locale: document.getElementById('locale').value,
            payment_method: document.getElementById('payment_method').value,
            first_name: document.getElementById('first_name').value,
            last_name: document.getElementById('last_name').value,
            email: document.getElementById('email').value,
            address: document.getElementById('address').value,
            city: document.getElementById('city').value,
            state: document.getElementById('state').value,
            country: document.getElementById('country').value,
        };

        if (!data.amount || parseFloat(data.amount) <= 0) {
            showError('Please enter a valid amount');
            return;
        }

        // Show loading state
        setLoading(true);

        try {
            // Step 1: Call our backend to get signed fields
            const response = await fetch('/api/checkout', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify(data),
            });

            if (!response.ok) {
                const errorData = await response.json();
                throw new Error(errorData.message || 'Failed to initiate checkout');
            }

            const signedData = await response.json();

            // Step 2: Create and submit hidden form to CyberSource
            submitToCyberSource(signedData);

        } catch (error) {
            console.error('Checkout error:', error);
            showError(error.message || 'An error occurred during checkout');
            setLoading(false);
        }
    });

    /**
     * Creates a hidden form with all the signed fields and submits it to CyberSource.
     * This redirects the customer to CyberSource's hosted payment page.
     */
    function submitToCyberSource(signedData) {
        const form = document.getElementById('cybersource-form');
        form.action = signedData.checkout_url;

        // Clear any existing inputs
        form.innerHTML = '';

        // All fields from backend including signature and all signed fields
        // We exclude checkout_url as it's the form action, not a data field
        const { checkout_url, ...formData } = signedData;

        // Create hidden input for each field
        for (const [name, value] of Object.entries(formData)) {
            const input = document.createElement('input');
            input.type = 'hidden';
            input.name = name;
            input.value = value !== undefined && value !== null ? value : '';
            form.appendChild(input);
        }

        // Submit the form → redirects to CyberSource hosted page
        form.submit();
    }

    function setLoading(loading) {
        payButton.disabled = loading;
        btnText.style.display = loading ? 'none' : 'inline';
        btnLoader.style.display = loading ? 'flex' : 'none';
    }

    function showError(message) {
        // Create a toast notification
        const toast = document.createElement('div');
        toast.style.cssText = `
            position: fixed;
            top: 1rem;
            right: 1rem;
            padding: 1rem 1.5rem;
            background: rgba(239, 68, 68, 0.15);
            border: 1px solid rgba(239, 68, 68, 0.3);
            border-radius: 12px;
            color: #ef4444;
            font-family: 'Inter', sans-serif;
            font-size: 0.9rem;
            font-weight: 500;
            z-index: 9999;
            backdrop-filter: blur(20px);
            -webkit-backdrop-filter: blur(20px);
            animation: slideIn 0.3s ease;
            max-width: 400px;
        `;
        toast.textContent = message;

        // Add animation keyframes
        const style = document.createElement('style');
        style.textContent = `
            @keyframes slideIn {
                from { opacity: 0; transform: translateX(20px); }
                to { opacity: 1; transform: translateX(0); }
            }
        `;
        document.head.appendChild(style);
        document.body.appendChild(toast);

        // Remove after 5 seconds
        setTimeout(() => {
            toast.style.opacity = '0';
            toast.style.transform = 'translateX(20px)';
            toast.style.transition = 'all 0.3s ease';
            setTimeout(() => {
                toast.remove();
                style.remove();
            }, 300);
        }, 5000);
    }
});
