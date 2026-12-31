-- Fails while a question does not have what its type used to require.
ALTER TABLE assessment_questions
    DROP CHECK chk_assessment_questions_pool_material,
    ADD CONSTRAINT chk_assessment_questions_pool_material
        CHECK (
            (
                pool IS NULL
                AND difficulty IS NULL
                AND lab_template_version_id IS NULL
                AND pcap_file IS NULL
            )
            OR
            (
                pool = 'wireshark'
                AND parent_question_id IS NULL
                AND difficulty IS NOT NULL
                AND lab_template_version_id IS NULL
                AND pcap_file IS NOT NULL
            )
            OR
            (
                pool = 'nmap'
                AND parent_question_id IS NULL
                AND difficulty IS NOT NULL
                AND lab_template_version_id IS NOT NULL
                AND pcap_file IS NULL
            )
            OR
            (
                pool = 'scenario'
                AND parent_question_id IS NULL
                AND pcap_file IS NULL
            )
        );
