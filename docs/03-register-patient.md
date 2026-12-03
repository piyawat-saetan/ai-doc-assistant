# Register a new patient

Register a patient once. After that, find them with *Search for a patient* and book appointments for the existing record.

## Before you start

Search for the patient first. Registering the same person twice creates two records with separate histories, and only an administrator can merge them.

## Steps

1. Go to **Patients → New patient**.
2. Fill in the required fields:
   - First name and last name
   - Date of birth
   - Mobile number (10 digits, starting with 0)
   - ID type and number: national ID (13 digits) or passport number
3. Optional fields: email, address, allergies, emergency contact.
4. Click **Save**.

The system gives each patient a **patient number (PN)** in the format `PN-` followed by 6 digits, for example `PN-000123`. The PN never changes.

## Duplicate warning

If the ID number or the same name + date of birth already exists, the system shows **Possible duplicate** with the matching record. Open the existing record instead of saving a new one. Save anyway only if they are different people (for example, twins with similar names).

## Sample record (training data)

The training environment includes this fake patient. Use it to practise; it is not a real person.

- Name: Somchai Testpatient
- PN: PN-000123
- Date of birth: 1 January 1990
- Mobile: 080-000-0001
- National ID: 1-0000-00000-01-1
- Allergy: penicillin
